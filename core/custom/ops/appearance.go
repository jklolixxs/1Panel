// SPDX-License-Identifier: GPL-3.0-only
package ops

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Appearance struct {
	Name    string `json:"name"`
	Welcome string `json:"welcome"`
	Icon    string `json:"icon"`
	Color   string `json:"color"`
}

var color = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)

func (a Appearance) Validate() error {
	if a.Color != "" && !color.MatchString(a.Color) {
		return errors.New("无效的主题色")
	}
	if a.Icon != "" && a.Icon != "cloud" && a.Icon != "box" && a.Icon != "terminal" && a.Icon != "leaf" {
		return errors.New("请选择内置图标")
	}
	if utf8.RuneCountInString(a.Name) > 24 || utf8.RuneCountInString(a.Welcome) > 72 ||
		strings.ContainsAny(a.Name+a.Welcome, "<>") || strings.IndexFunc(a.Name+a.Welcome, unicode.IsControl) != -1 {
		return errors.New("名称最多 24 字，登录提示最多 72 字，仅支持纯文本")
	}
	return nil
}
func LoadLook(base string) Appearance {
	f := filepath.Join(base, "1panel", "personal", "appearance.json")
	var value Appearance
	b, e := os.ReadFile(f)
	if e != nil || json.Unmarshal(b, &value) != nil || value.Validate() != nil {
		return Appearance{}
	}
	return value
}
func (a Appearance) Save(base string) error {
	if e := a.Validate(); e != nil {
		return e
	}
	return save(filepath.Join(base, "1panel", "personal", "appearance.json"), a)
}
