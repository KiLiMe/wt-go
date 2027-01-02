package desktop

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"

	"vivaterm/internal/action"
	"vivaterm/locales"
)

func macMenuItem(t *testing.T, w *Window, menuTitle, itemTitle string) app.MenuBarItem {
	t.Helper()
	for _, menu := range macMenuBar(w) {
		if menu.Title != menuTitle {
			continue
		}
		for _, item := range menu.Items {
			if item.Title == itemTitle {
				return item
			}
		}
	}
	t.Fatalf("macOS menu %q has no item %q", menuTitle, itemTitle)
	return app.MenuBarItem{}
}

func checkMenuChord(t *testing.T, item app.MenuBarItem, want keymap.Chord) {
	t.Helper()
	if want != (keymap.Chord{}) && !item.Shortcut.Valid() {
		t.Errorf("menu item %q has invalid shortcut %+v", item.Title, item.Shortcut)
	}
	if item.Shortcut != want {
		t.Errorf("menu item %q shortcut = %+v, want %+v", item.Title, item.Shortcut, want)
	}
}

func TestMacMenuBarModel(t *testing.T) {
	language("en")
	defer language("en")
	w := &Window{}
	menus := macMenuBar(w)
	if len(menus) != 2 {
		t.Fatalf("menus = %d, want File and Edit", len(menus))
	}
	file, edit := menus[0], menus[1]
	if file.Title != locales.File() || edit.Title != locales.Edit() {
		t.Fatalf("menu titles = %q, %q", file.Title, edit.Title)
	}
	wantFile := []struct {
		title    string
		shortcut keymap.Chord
	}{
		{action.Title(action.TabNew), keymap.Chord{}},
		{action.Title(action.TabClose), keymap.Chord{}},
		{"", keymap.Chord{}},
		{locales.CloseWindow(), keymap.Chord{Modifiers: gfx.ModifierMeta, Char: 'w'}},
		{locales.Settings(), keymap.Chord{Modifiers: gfx.ModifierMeta, Char: ','}},
	}
	if len(file.Items) != len(wantFile) {
		t.Fatalf("File items = %d, want %d", len(file.Items), len(wantFile))
	}
	for i, want := range wantFile {
		item := file.Items[i]
		if want.title == "" {
			if !item.Separator || item.OnSelect != nil {
				t.Errorf("File item %d = %+v, want separator", i, item)
			}
			continue
		}
		if item.Separator || item.Title != want.title || item.OnSelect == nil {
			t.Errorf("File item %d = %+v, want %q with action", i, item, want.title)
		}
		checkMenuChord(t, item, want.shortcut)
	}

	wantEdit := []struct {
		title    string
		shortcut keymap.Chord
	}{
		{locales.Undo(), keymap.Chord{Modifiers: gfx.ModifierMeta, Char: 'z'}},
		{locales.Redo(), keymap.Chord{Modifiers: gfx.ModifierMeta | gfx.ModifierShift, Char: 'z'}},
		{"", keymap.Chord{}},
		{locales.Cut(), keymap.Chord{Modifiers: gfx.ModifierMeta, Char: 'x'}},
		{locales.Copy(), keymap.Chord{Modifiers: gfx.ModifierMeta, Char: 'c'}},
		{locales.Paste(), keymap.Chord{Modifiers: gfx.ModifierMeta, Char: 'v'}},
		{locales.SelectAll(), keymap.Chord{Modifiers: gfx.ModifierMeta, Char: 'a'}},
	}
	if len(edit.Items) != len(wantEdit) {
		t.Fatalf("Edit items = %d, want %d", len(edit.Items), len(wantEdit))
	}
	for i, want := range wantEdit {
		item := edit.Items[i]
		if want.title == "" {
			if !item.Separator || item.OnSelect != nil {
				t.Errorf("Edit item %d = %+v, want separator", i, item)
			}
			continue
		}
		if item.Separator || item.Title != want.title || item.OnSelect == nil {
			t.Errorf("Edit item %d = %+v, want %q with action", i, item, want.title)
		}
		checkMenuChord(t, item, want.shortcut)
	}
}

func TestMacMenuInstallAndLanguageSync(t *testing.T) {
	language("en")
	defer language("en")
	var calls [][]app.Menu
	w := &Window{}
	w.enableMenuBar(func(menus []app.Menu) error {
		calls = append(calls, menus)
		return nil
	})
	if len(calls) != 1 || calls[0][0].Title != "File" || calls[0][1].Title != "Edit" {
		t.Fatalf("initial menu install = %+v", calls)
	}
	w.syncMenuBarLanguage()
	if len(calls) != 1 {
		t.Fatalf("unchanged language rebuilt menu: %d calls", len(calls))
	}
	language("zh-Hans")
	w.syncMenuBarLanguage()
	if len(calls) != 2 || calls[1][0].Title != "文件" || calls[1][1].Title != "编辑" {
		t.Fatalf("language change did not rebuild menus: %+v", calls)
	}
	w.syncMenuBarLanguage()
	if len(calls) != 2 {
		t.Fatalf("same language rebuilt menu again: %d calls", len(calls))
	}
}

func TestMacMenuInstallEdgeCases(t *testing.T) {
	language("en")
	defer language("en")
	var w Window
	w.enableMenuBar(nil)
	if w.setMenuBar != nil {
		t.Fatal("enableMenuBar(nil) installed a setter")
	}
	w.syncMenuBarLanguage()
	if w.setMenuBar != nil {
		t.Fatal("syncMenuBarLanguage before install installed a setter")
	}

	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	w.enableMenuBar(func([]app.Menu) error { return errors.New("menu failed") })
	if !strings.Contains(buf.String(), "vivaterm: install menu bar: menu failed") {
		t.Fatalf("install error log = %q", buf.String())
	}

	calls := 0
	var w2 Window
	w2.enableMenuBar(func([]app.Menu) error {
		calls++
		if calls > 1 {
			return errors.New("rebuild failed")
		}
		return nil
	})
	language("zh-Hans")
	w2.syncMenuBarLanguage()
	if !strings.Contains(buf.String(), "vivaterm: install menu bar: rebuild failed") {
		t.Fatalf("rebuild error log = %q", buf.String())
	}
}
