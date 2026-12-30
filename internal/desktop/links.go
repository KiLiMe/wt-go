package desktop

import (
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vivaui/viva/app"

	"wtgo/internal/fault"
	"wtgo/internal/store"
	"wtgo/internal/sys"
	"wtgo/internal/termview"
)

func linkSettings(l store.Links) termview.LinkSettings {
	return termview.LinkSettings{Open: l.Open, Program: l.Program, URL: l.URL, Path: l.Path, Hover: l.Hover}
}

// openLink opens a link clicked in a terminal: a URL with the desktop's
// browser and a path with its associated program. A relative path resolves
// against the shell's reported directory, else where the pane started.
func (w *Window) openLink(kind, link, dir string) {
	if link == "" {
		return
	}
	if target := urlOf(link); target != "" && kind != "path" {
		if err := app.OpenURL(target); err != nil {
			w.linkNote(err)
		}
		return
	}
	path := pathOfLink(link)
	if path == "" {
		if err := app.OpenURL(link); err != nil {
			w.linkNote(err)
		}
		return
	}
	path = sys.ExpandPath(path)
	if !filepath.IsAbs(path) && dir != "" {
		dir = dirPath(dir)
		if dir != "" {
			path = filepath.Join(dir, path)
		}
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	if err := app.OpenPath(path); err != nil {
		w.linkNote(err)
	}
}

func (w *Window) linkNote(err error) {
	log.Printf("wt-go: %s", fault.Line(fault.OpenLink, err.Error()))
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
			return p
		}
	}
	if urlOf(link) != "" {
		return ""
	}
	for {
		i := strings.LastIndexByte(link, ':')
		if i <= 1 || !digits(link[i+1:]) {
			return link
		}
		link = link[:i]
	}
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
