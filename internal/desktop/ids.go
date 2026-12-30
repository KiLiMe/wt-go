package desktop

import (
	"hash/fnv"

	"github.com/vivaui/viva/gfx"
)

var (
	navScope      = widgetIDs.Feature("desktop.nav")
	prefsCtlScope = widgetIDs.Feature("desktop.prefs")
)

// scopedID names a control within a scope from a string. It is deterministic
// across frames without growing the identity tree while painting, and the
// chance of a collision among a page's controls is far below noticing.
func scopedID(scope gfx.Scope, key string) gfx.ID {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return scope.At(int(h.Sum32() & 0x3fffffff))
}

func prefsID(name string) gfx.ID   { return scopedID(prefsCtlScope, name) }
func navID(name string) gfx.ID     { return scopedID(navScope, name) }
func popupID(name string) gfx.ID   { return scopedID(popupScope, name) }
func tabMenuID(name string) gfx.ID { return scopedID(tabMenuScope, name) }
