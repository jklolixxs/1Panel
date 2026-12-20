package migrations

import (
	"github.com/1Panel-dev/1Panel/core/init/migration/helper"
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

var AddPersonalMenu = &gormigrate.Migration{
	ID:      "jklolixxs-20261220-personal",
	Migrate: func(tx *gorm.DB) error { return helper.UpdateHideMenu(tx, helper.InsertPersonal) },
}
