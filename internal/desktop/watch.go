package desktop

import (
	"log"
	"slices"

	"github.com/vivaui/viva/app"

	"wtgo/internal/store"
	"wtgo/internal/sys"
)

func (w *Window) watchSettings() {
	dir, err := sys.ConfigDir()
	if err == nil {
		w.watch, err = app.WatchDirectory(dir, w.inv.Invalidate)
	}
	if err != nil {
		log.Printf("settings watch: %v", err)
	}
}

func (w *Window) wake() {
	if w.watch == nil {
		return
	}
	changes := w.watch.Changes(nil)
	if !changes.Resync && !slices.Contains(changes.Names, "settings.json") {
		return
	}
	w.reload()
}

func (w *Window) reload() {
	data, exists, err := sys.ReadSettings()
	if err != nil {
		w.err = err
		return
	}
	if !exists {
		return
	}
	settings, err := store.Parse(data)
	if err != nil {
		w.err = err
		return
	}
	if !store.Equal(settings, w.settings) {
		w.apply(settings)
	}
	w.err = nil
}
