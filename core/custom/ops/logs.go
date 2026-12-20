// SPDX-License-Identifier: GPL-3.0-only
// Read bounded local access logs. Return time buckets, never IPs, URLs or request bodies.
package ops

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Site struct {
	ID        uint   `json:"id"`
	Domain    string `json:"domain"`
	Alias     string `json:"-"`
	Status    string `json:"status"`
	Type      string `json:"type"`
	Protocol  string `json:"protocol"`
	AccessLog bool   `json:"accessLog"`
	Port      int    `json:"port"`
}
type Traffic struct {
	Requests int64    `json:"requests"`
	Bytes    int64    `json:"bytes"`
	Codes    [5]int64 `json:"codes"`
	Timed    int64    `json:"timed"`
	Slow     int64    `json:"slow"`
}
type Point struct {
	Time int64 `json:"time"`
	Traffic
}
type SiteStats struct {
	Site
	Traffic
	Missing string `json:"missing,omitempty"`
	Skipped int64  `json:"skipped"`
	Partial bool   `json:"partial"`
	Last    int64  `json:"last"`
}
type LogSummary struct {
	Traffic
	Start int64       `json:"start"`
	End   int64       `json:"end"`
	Sites []SiteStats `json:"sites"`
	Trend []Point     `json:"trend"`
}
type record struct {
	at      time.Time
	status  int
	bytes   int64
	elapsed float64
}

var combined = regexp.MustCompile(`\[([0-9]{2}/[A-Za-z]{3}/[0-9]{4}:[0-9:]{8} [+-][0-9]{4})\]\s+"[^"]*"\s+([1-5][0-9]{2})\s+([0-9]+|-)($|\s)`)
var duration = regexp.MustCompile(`(?:^|\s)(?:rt|request_time)="?([0-9]+(?:\.[0-9]+)?)"?(?:\s|$)`)
var aliasPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,190}$`)

func parseRecord(line string) (record, bool) {
	r := record{elapsed: -1}
	var ts, code, size, seconds string
	if strings.HasPrefix(line, "{") {
		var object map[string]json.RawMessage
		if json.Unmarshal([]byte(line), &object) != nil {
			return r, false
		}
		field := func(keys ...string) string {
			for _, key := range keys {
				if v, ok := object[key]; ok {
					return strings.Trim(string(v), "\"")
				}
			}
			return ""
		}
		ts = field("time_iso8601", "time_local", "@timestamp", "time")
		code = field("status")
		size = field("body_bytes_sent", "bytes_sent")
		seconds = field("request_time", "rt")
	} else {
		loc := combined.FindStringSubmatchIndex(line)
		if len(loc) < 8 {
			return r, false
		}
		ts, code, size = line[loc[2]:loc[3]], line[loc[4]:loc[5]], line[loc[6]:loc[7]]
		if m := duration.FindStringSubmatch(line[loc[1]:]); len(m) > 1 {
			seconds = m[1]
		}
	}
	var err error
	if strings.Contains(ts, "/") {
		r.at, err = time.Parse("02/Jan/2006:15:04:05 -0700", ts)
	} else {
		r.at, err = time.Parse(time.RFC3339, ts)
	}
	if err != nil {
		return r, false
	}
	if r.status, err = strconv.Atoi(code); err != nil || r.status < 100 || r.status >= 600 {
		return r, false
	}
	if size != "-" {
		if r.bytes, err = strconv.ParseInt(size, 10, 44); err != nil || r.bytes < 0 {
			return r, false
		}
	}
	if value, e := strconv.ParseFloat(seconds, 64); e == nil && value >= 0 && value < 7*86400 {
		r.elapsed = value
	}
	return r, true
}
func (t *Traffic) add(r record) {
	t.Requests++
	t.Codes[r.status/100-1]++
	t.Bytes += r.bytes
	if r.elapsed >= 0 {
		t.Timed++
		if r.elapsed >= 1 {
			t.Slow++
		}
	}
}

// Open each component within the panel's configured root. Refuse symlinks even
// when they would lead to another site on the same filesystem.
func siteRoot(web string, s Site, subdir string) (*os.Root, error) {
	if !filepath.IsAbs(web) || !aliasPattern.MatchString(s.Alias) || s.ID == 0 {
		return nil, errors.New("站点路径无效")
	}
	root, err := os.OpenRoot(web)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"sites", s.Alias, subdir} {
		st, e := root.Lstat(name)
		if e != nil || !st.IsDir() {
			root.Close()
			return nil, errors.New("站点目录不存在或为链接")
		}
		next, e := root.OpenRoot(name)
		root.Close()
		if e != nil {
			return nil, e
		}
		root = next
	}
	return root, nil
}
func openLog(web string, s Site) (*os.File, int64, error) {
	root, err := siteRoot(web, s, "log")
	if err != nil {
		return nil, 0, err
	}
	defer root.Close()
	st, err := root.Lstat("access.log")
	if err != nil || !st.Mode().IsRegular() {
		return nil, 0, errors.New("没有可用的访问日志")
	}
	f, err := openRegular(root, "access.log", st)
	if err != nil {
		return nil, 0, err
	}
	return f, st.Size(), nil
}
func (summary *LogSummary) read(ctx context.Context, f *os.File, size, limit int64, site *SiteStats) error {
	start := max(0, size-limit)
	reader := bufio.NewReaderSize(io.NewSectionReader(f, start, size-start), 32<<10)
	if start > 0 {
		site.Partial = true
		var prev [1]byte
		if _, err := f.ReadAt(prev[:], start-1); err != nil || prev[0] != '\n' {
			for {
				_, err := reader.ReadSlice('\n')
				if err != bufio.ErrBufferFull {
					break
				}
			}
		}
	}
	skip := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			skip = true
			continue
		}
		if err != nil && err != io.EOF {
			return err
		}
		if skip {
			site.Skipped++
			skip = false
		} else if len(raw) > 0 {
			row, ok := parseRecord(strings.TrimSpace(string(raw)))
			if !ok {
				site.Skipped++
			} else if t := row.at.UnixMilli(); t >= summary.Start && t < summary.End {
				bucket := int((t - summary.Start) * int64(len(summary.Trend)) / (summary.End - summary.Start))
				summary.Trend[bucket].add(row)
				summary.Traffic.add(row)
				site.Traffic.add(row)
				site.Last = max(site.Last, t)
			}
		}
		if err == io.EOF {
			break
		}
	}
	return nil
}
func Analyze(ctx context.Context, web string, sites []Site, days int, end time.Time) (LogSummary, error) {
	buckets := 24
	if days == 7 {
		buckets = 7
	} else if days != 1 {
		return LogSummary{}, fmt.Errorf("时间范围必须为一天或七天")
	}
	summary := LogSummary{Sites: []SiteStats{}, Start: end.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli(), End: end.UnixMilli(), Trend: make([]Point, buckets)}
	for i := range summary.Trend {
		summary.Trend[i].Time = summary.Start + int64(i)*(summary.End-summary.Start)/int64(buckets)
	}
	limit := int64(48 << 20)
	for _, site := range sites {
		if ctx.Err() != nil {
			return LogSummary{}, ctx.Err()
		}
		row := SiteStats{Site: site}
		if !site.AccessLog {
			row.Missing = "未开启访问日志"
		} else if limit == 0 {
			row.Missing = "本次读取达到 48 MiB 上限"
			row.Partial = true
		} else {
			f, size, err := openLog(web, site)
			if err != nil {
				row.Missing = "当前日志不可读"
			} else {
				n := min(size, 8<<20, limit)
				err = summary.read(ctx, f, size, n, &row)
				f.Close()
				limit -= n
				if err != nil {
					row.Missing = "日志读取中断"
					row.Partial = true
				}
			}
		}
		summary.Sites = append(summary.Sites, row)
	}
	return summary, ctx.Err()
}
