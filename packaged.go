//go:build packaged

package main

import (
	_ "embed"
	"strings"

	"vivaterm/internal/cli"
)

//go:embed viva.toml
var manifest string

func init() {
	for line := range strings.Lines(manifest) {
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "version" {
			cli.SetPackagedVersion(strings.Trim(strings.TrimSpace(value), `"`))
			return
		}
	}
	panic("missing application version in viva.toml")
}
