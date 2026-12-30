package desktop

import (
	"bytes"
	"errors"
	"log"
	"slices"

	"github.com/vivaui/viva/app"

	"wtgo/internal/fault"
	"wtgo/internal/store"
	"wtgo/internal/sys"
	"wtgo/locales"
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

// forgetSettingsError drops the reason the file was rejected, once it is
// readable again or gone. Keeping it would make the settings page keep
// claiming the file is broken after it was repaired outside the window.
func (w *Window) forgetSettingsError() {
	w.badData = nil
	w.clearSettingsError()
}

func (w *Window) reload() {
	data, exists, err := sys.ReadSettings()
	if err != nil {
		line := fault.Line(fault.BadSettings, err.Error())
		log.Printf("wt-go: %s", line)
		w.setSettingsError(errors.New(line))
		if w.prefs != nil {
			w.prefs.note = locales.ErrSettings(err.Error())
		}
		w.inv.Invalidate()
		return
	}
	if !exists {
		// A file that was deleted takes its error and conflict note with it;
		// the window keeps the last valid settings it showed.
		w.forgetSettingsError()
		if w.prefs != nil {
			w.prefs.note = ""
		}
		w.inv.Invalidate()
		return
	}
	if w.prefs != nil {
		// The same invalid content that was already recorded while the window
		// was clean (or at startup) is still that fact, not a new external
		// edit: keep badData so the settings page may still overwrite it.
		if w.badData != nil && bytes.Equal(data, w.badData) {
			w.inv.Invalidate()
			return
		}
		if w.prefsDirty() {
			// A draft being edited is never overwritten by the watcher, and
			// bytes that turn invalid under a draft are NOT recorded as badData:
			// Save must refuse them as an external edit. Only a bad file that
			// was a fact while clean/startup may be overwritten.
			w.forgetSettingsError()
			if w.prefs.baseData == nil || !bytes.Equal(data, w.prefs.baseData) {
				w.prefs.note = locales.SettingsChangedNote()
			} else {
				w.prefs.note = ""
			}
			w.inv.Invalidate()
			return
		}
		settings, perr := parseSettings(data)
		if perr != nil {
			w.badData = data
			line := fault.Line(faultCode(perr), perr.Error())
			log.Printf("wt-go: %s", line)
			w.setSettingsError(errors.New(line))
			w.prefs.note = locales.ErrSettings(perr.Error())
			w.inv.Invalidate()
			return
		}
		// The watcher also sees the window's own save: the same bytes as the
		// base are not an external change and must not erase the "Saved" note.
		hadError := w.badData != nil || w.settingsErr
		sameAsBase := w.prefs.baseData != nil && bytes.Equal(data, w.prefs.baseData)
		w.forgetSettingsError()
		if sameAsBase {
			if hadError {
				w.prefs.note = ""
			}
			w.inv.Invalidate()
			return
		}
		w.prefs.base = settings.Clone()
		w.prefs.baseData = data
		w.settingsData = data
		w.clearSchemeCache()
		w.apply(settings)
		w.prefs.validation = ""
		w.prefs.note = ""
		w.resetEditors()
		if w.profileByID(w.prefs.editingID) == nil && (w.prefs.editingID != "" || w.prefs.page == pageProfiles) {
			w.selectFirstProfile()
		} else {
			w.syncEditingShape()
		}
		w.inv.Invalidate()
		return
	}
	settings, perr := parseSettings(data)
	if perr != nil {
		w.badData = data
		line := fault.Line(faultCode(perr), perr.Error())
		log.Printf("wt-go: %s", line)
		w.setSettingsError(errors.New(line))
		w.inv.Invalidate()
		return
	}
	w.forgetSettingsError()
	w.settingsData = data
	w.clearSchemeCache()
	if !store.Equal(settings, w.settings) {
		w.apply(settings)
	}
	w.inv.Invalidate()
}
