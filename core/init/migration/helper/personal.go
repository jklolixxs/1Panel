package helper

import "github.com/1Panel-dev/1Panel/core/app/dto"

func PersonalMenu() dto.ShowMenu {
	return dto.ShowMenu{ID: "9200", Title: "menu.personal", Label: "Personal-Menu", Path: "/personal/mobile", Sort: 1050, IsShow: true,
		Children: []dto.ShowMenu{
			{ID: "9201", Title: "menu.PersonalMobile", Label: "PersonalMobile", Path: "/personal/mobile", IsShow: true, Sort: 100},
			{ID: "9202", Title: "menu.PersonalWaf", Label: "PersonalWaf", Path: "/personal/waf", IsShow: true, Sort: 200},
			{ID: "9203", Title: "menu.PersonalNodes", Label: "PersonalNodes", Path: "/personal/nodes", IsShow: true, Sort: 300},
			{ID: "9204", Title: "menu.PersonalReports", Label: "PersonalReports", Path: "/personal/reports", IsShow: true, Sort: 400},
			{ID: "9205", Title: "menu.PersonalMonitor", Label: "PersonalMonitor", Path: "/personal/monitor", IsShow: true, Sort: 500},
			{ID: "9206", Title: "menu.PersonalSync", Label: "PersonalSync", Path: "/personal/sync", IsShow: true, Sort: 600},
			{ID: "9207", Title: "menu.PersonalIntegrity", Label: "PersonalIntegrity", Path: "/personal/integrity", IsShow: true, Sort: 700},
			{ID: "9208", Title: "menu.PersonalAvailability", Label: "PersonalAvailability", Path: "/personal/availability", IsShow: true, Sort: 800},
			{ID: "9209", Title: "menu.PersonalAppearance", Label: "PersonalAppearance", Path: "/personal/appearance", IsShow: true, Sort: 900},
		}}
}

// Keep all user visibility choices, positions and unrelated entries.
func InsertPersonal(menus []dto.ShowMenu) []dto.ShowMenu {
	for _, m := range menus {
		if m.Label == "Personal-Menu" {
			return menus
		}
	}
	return UpsertMenuByLabel(menus, PersonalMenu(), "Toolbox-Menu")
}
