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
	settings, err := parseSettings(data)
	if err != nil {
		w.err = err
		if w.prefs != nil {
			w.prefs.note = err.Error()
		}
		return
	}
	if w.prefs != nil {
		// A draft being edited is never overwritten by the watcher; the save
		// will refuse because the bytes on disk changed.
		if w.prefsDirty() {
			return
		}
		w.prefs.base = settings.Clone()
		w.prefs.baseData = data
		w.settingsData = data
		w.apply(settings)
		w.prefs.validation = ""
		w.resetEditors()
		w.err = nil
		return
	}
	w.settingsData = data
	if !store.Equal(settings, w.settings) {
		w.apply(settings)
	}
	w.err = nil
}
