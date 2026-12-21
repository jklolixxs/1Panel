package migrations

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
)

func TestStandaloneXrayUpgrade(t *testing.T) {
	old := []dto.ShowMenu{
		{ID: "9", Label: "Toolbox-Menu", IsShow: false, Sort: 7},
		{ID: "4", Label: "Website-Menu", IsShow: true, Children: []dto.ShowMenu{
			{ID: "31", Label: "Website", IsShow: false},
			{ID: "9101", Label: "PersonalXray", IsShow: false},
			{ID: "35", Label: "SSL-DNS-RECORD", IsShow: true},
		}},
		{ID: "9200", Label: "Personal-Menu", IsShow: true},
		{ID: "11", Label: "Xpack-Menu", IsShow: true},
	}
	menus := standaloneXray(old)
	if len(menus) != 4 || menus[0].Sort != 7 || menus[0].IsShow || len(menus[1].Children) != 2 ||
		menus[1].Children[0].IsShow || menus[1].Children[1].ID != "35" ||
		menus[2].Path != "/xray" || menus[2].IsShow || menus[3].ID != "11" {
		t.Fatal(menus)
	}
	if !reflect.DeepEqual(menus, standaloneXray(menus)) {
		t.Fatal("migration is not idempotent")
	}
}
func TestStandaloneFresh(t *testing.T) {
	var menus []dto.ShowMenu
	if err := json.Unmarshal([]byte(helper.LoadMenus()), &menus); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(menus, standaloneXray(menus)) {
		t.Fatal("fresh menu changed")
	}
	count := 0
	for i, m := range menus {
		if m.Label == "Xray-Menu" {
			count++
			if !m.IsShow || i == 0 || menus[i-1].Label != "Website-Menu" {
				t.Fatal(m)
			}
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}
