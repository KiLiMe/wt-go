//go:build !linux

package sys

// FixTextColor is the legacy MyGo/cairo no-op on non-Linux systems: they
// rasterize glyphs through APIs that already hand MyGo the coverage it asked
// for. The Viva desktop front end never calls it.
func FixTextColor() bool { return true }
