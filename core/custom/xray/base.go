package xray

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
)

// A dry-run copy for a single new fragment. Do not pass an existing inbound
// (especially a separately managed encrypted inbound) to the kernel, or put
// temporary configuration files in the operator's watched directory.
func (w Workspace) validationCopy(r report, fragment []byte) ([]byte, error) {
	dir, err := directory(w.folder())
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var merged map[string]json.RawMessage
	if json.Unmarshal(fragment, &merged) != nil || merged["inbounds"] == nil {
		return nil, errFormat
	}
	var outbound []json.RawMessage
	var tags []string
	for _, f := range w.Files {
		if f.Pending {
			continue
		}
		raw, _, err := read(dir, f.Name)
		if err != nil || hash(raw) != r.files[f.Name] {
			return nil, errChanged
		}
		plain, err := jsonObject(raw)
		if err != nil {
			return nil, err
		}
		var parts map[string]json.RawMessage
		if json.Unmarshal(plain, &parts) != nil {
			return nil, errFormat
		}
		for key, value := range parts {
			if string(value) == "null" {
				continue
			}
			switch strings.ToLower(key) {
			case "inbounds":
				continue
			case "outbounds":
				var rows []json.RawMessage
				if json.Unmarshal(value, &rows) != nil {
					return nil, errFormat
				}
				var before []json.RawMessage
				var beforeTags []string
				for _, v := range rows {
					var ob struct{ Tag, Protocol string }
					if json.Unmarshal(v, &ob) != nil || ob.Protocol == "" {
						return nil, errors.New("已有出站配置不完整，请检查后再新增分片。")
					}
					if i := slices.Index(tags, ob.Tag); i >= 0 {
						outbound[i] = v
					} else if strings.Contains(strings.ToLower(path.Join(w.Path, f.Name)), "tail") {
						outbound = append(outbound, v)
						tags = append(tags, ob.Tag)
					} else {
						before = append(before, v)
						beforeTags = append(beforeTags, ob.Tag)
					}
				}
				outbound = append(before, outbound...)
				tags = append(beforeTags, tags...)
			case "env":
				var base, overlay map[string]json.RawMessage
				if json.Unmarshal(value, &overlay) != nil {
					return nil, errFormat
				}
				if src := merged["env"]; src != nil {
					if json.Unmarshal(src, &base) != nil {
						return nil, errFormat
					}
					for name, v := range overlay {
						base[name] = v
					}
					merged["env"], _ = json.Marshal(base)
				} else {
					merged["env"] = value
				}
			default:
				merged[key] = value
			}
		}
	}
	if len(outbound) == 0 {
		return nil, errors.New("未找到基础配置中的 outbounds。请先确认原有出站配置，或下载分片。面板不会补写出站。")
	}
	merged["outbounds"], _ = json.Marshal(outbound)
	return json.Marshal(merged)
}
