package migrations

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// The sidebar is built from the saved menu, so a new page needs an entry there.
var AddCustomMenu = &gormigrate.Migration{
	ID: "jklolixxs-20261220-edge",
	Migrate: func(tx *gorm.DB) error {
		return helper.UpsertChildMenuByLabel(tx, "Website-Menu", dto.ShowMenu{
			ID:       "9101",
			Disabled: false,
			Title:    "menu.xray",
			IsShow:   true,
			Label:    "PersonalXray",
			Path:     "/websites/xray",
			Sort:     210,
		}, "SSL")
	},
}
