package helper

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"testing"
)

func TestPersonalMenuKeepsLocalChoices(t *testing.T) {
	orig := []dto.ShowMenu{{Label: "Website-Menu", IsShow: false, Sort: 401}, {Label: "Toolbox-Menu", Sort: 499}, {Label: "Another", IsShow: true}}
	got := InsertPersonal(orig)
	if len(got) != 4 || len(got[2].Children) != 9 || got[0].IsShow || got[1].Sort != 499 || got[3].Label != "Another" {
		t.Fatal(got)
	}
	got[2].IsShow = false
	got[2].Children[0].Sort = 817
	got = InsertPersonal(got)
	if len(got) != 4 || got[2].IsShow || got[2].Children[0].Sort != 817 {
		t.Fatal("existing menu changed")
	}
}
