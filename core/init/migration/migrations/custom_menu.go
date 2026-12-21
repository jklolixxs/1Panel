package migrations

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

var AddXrayMenu = &gormigrate.Migration{
	ID:      "20261221-standalone-xray",
	Migrate: func(tx *gorm.DB) error { return helper.UpdateHideMenu(tx, standaloneXray) },
}

// Only retire entries installed by the previous custom build. Keep user ordering
// and carry the visibility choice across the move out of Websites.
func standaloneXray(menus []dto.ShowMenu) []dto.ShowMenu {
	item := helper.XrayMenu()
	result := make([]dto.ShowMenu, 0, len(menus)+1)
	found := false
	for _, group := range menus {
		if group.Label == "Personal-Menu" && group.ID == "9200" {
			continue
		}
		if group.Label == "Website-Menu" {
			children := group.Children[:0]
			for _, child := range group.Children {
				if child.Label == "PersonalXray" && child.ID == "9101" {
					item.IsShow = child.IsShow
					continue
				}
				children = append(children, child)
			}
			group.Children = children
		}
		if group.Label == item.Label {
			found = true
		}
		result = append(result, group)
	}
	if found {
		return result
	}
	return helper.UpsertMenuByLabel(result, item, "Website-Menu")
}
