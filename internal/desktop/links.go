package desktop

import (
	"errors"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"vivaterm/internal/fault"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

func linkSettings(l store.Links) termview.LinkSettings {
	return termview.LinkSettings{Open: l.Open, Program: l.Program, URL: l.URL, Path: l.Path, Hover: l.Hover}
}

// openLink opens a link clicked in a terminal: a URL with the desktop's
// opener and a path with its associated program. The window's own opener is
// used rather than the UI toolkit's because it accepts every scheme the
// desktop does (ftp and mailto as well as http), and because its failure is
// shown on the window instead of being dropped. A relative path resolves
// against the shell's reported directory, else where the pane started.
func (w *Window) openLink(kind, link, dir string) {
	if link == "" {
		return
	}
	if strings.HasPrefix(strings.ToLower(link), "file://") {
		if path := pathOfLink(link); path != "" {
			w.openLocalPath(path, "")
		}
		return
	}
	if target := urlOf(link); target != "" {
		w.openURL(target)
		return
	}
	path := pathOfLink(link)
	if path == "" {
		w.openURL(link)
		return
	}
	w.openLocalPath(path, dir)
}

func (w *Window) openURL(target string) {
	if err := sys.OpenURL(target); err != nil {
		w.linkNote(err)
	}
}

func (w *Window) openLocalPath(path, dir string) {
	path = sys.ExpandPath(path)
	if !filepath.IsAbs(path) && dir != "" {
		if d := dirPath(dir); d != "" {
			path = filepath.Join(d, path)
		}
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	if err := sys.OpenPath(path); err != nil {
		w.linkNote(err)
	}
}

func (w *Window) linkNote(err error) {
	line := fault.Line(fault.OpenLink, err.Error())
	log.Printf("vivaterm: %s", line)
	note := locales.ErrOpenLink(line)
	if w.prefs != nil {
		w.prefs.note = note
		w.transientNote = note
	}
	w.setError(errors.New(note))
	w.inv.Invalidate()
}

// urlOf is the URL a link names, or "" for a path. A scheme needs a colon and
// an authority or opaque part; a Windows drive letter is not one.
func urlOf(link string) string {
	if strings.HasPrefix(strings.ToLower(link), "mailto:") {
		return link
	}
	i := strings.Index(link, "://")
	if i <= 0 || strings.ContainsAny(link[:i], "/\\") {
		return ""
	}
	return link
}

// pathOfLink is the path a printed link names, with the :line or :line:col
// suffix the terminal appends removed.
func pathOfLink(link string) string {
	if strings.HasPrefix(strings.ToLower(link), "file://") {
		if u, err := url.Parse(link); err == nil {
			p := u.Path
			if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
				p = p[1:]
			}
			return termview.PathWithoutPlace(p)
		}
	}
	if urlOf(link) != "" {
		return ""
	}
	return termview.PathWithoutPlace(link)
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func dirPath(dir string) string {
	dir = strings.TrimSpace(dir)
	if u, err := url.Parse(dir); err == nil && strings.EqualFold(u.Scheme, "file") {
		p := u.Path
		if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		return p
	}
	return dir
}
