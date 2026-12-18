package locales_test

import (
	"testing"
	"wtgo/locales"
)

func TestPastePlural(t *testing.T) {
	if got := locales.In("en").ConfirmPasteText(1); got != "This pastes 1 line into the pane." {
		t.Fatal(got)
	}
	if got := locales.In("en").ConfirmPasteText(3); got != "This pastes 3 lines into the pane." {
		t.Fatal(got)
	}
	if got := locales.In("zh-CN").ConfirmPasteText(3); got != "这会往窗格里粘贴 3 行。" {
		t.Fatal(got)
	}
}
