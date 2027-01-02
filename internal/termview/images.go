package termview

import (
	"slices"
	"sync/atomic"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal/vt"
)

// nextBitmapID allocates process-wide bitmap identities: Viva renderers cache
// uploaded textures by id, so two panes' images must never share one.
var nextBitmapID atomic.Uint64

// Image layers as Ghostty draws Kitty graphics by z: below all cell
// backgrounds, between backgrounds and text, or above text.
const (
	imageLayerBelowBackground = iota
	imageLayerBelowText
	imageLayerAboveText
)

type shownImage struct {
	bmp        gfx.Bitmap
	src        gfx.Rect
	x, y, w, h float32
	z          int32
	layer      int
}

type cachedImage struct {
	gen  uint64
	bmp  gfx.Bitmap
	seen bool
}

func imageLayerOf(z int32) int {
	switch {
	case z < -(1 << 30):
		return imageLayerBelowBackground
	case z < 0:
		return imageLayerBelowText
	}
	return imageLayerAboveText
}

// readImages collects the placements that show on the current screen and
// caches each image's premultiplied BGRA bitmap by image id and generation.
// Bitmaps no placement showed this frame are dropped so clearing, deleting or
// scrolling images away frees their pixels.
func (v *View) readImages() {
	// Clear the backing array too, so replaced bitmaps no longer stay alive
	// through the previous frame's shown images while the new ones decode.
	clear(v.images)
	v.images = v.images[:0]
	if v.imageSession != v.Session {
		// Bitmap generations are per terminal; a replaced or closed session's
		// cached pixels must not leak into the next one.
		v.imageSession = v.Session
		v.imageCache = nil
		v.virtual = nil
		v.holders = nil
	}
	if v.virtual != nil {
		clear(v.virtual)
	}
	for _, c := range v.imageCache {
		c.seen = false
	}
	if v.Session != nil {
		v.Session.Placements(func(pl vt.Placement) {
			if pl.Virtual {
				bmp, ok := v.imageBitmap(pl.ImageID)
				if !ok {
					return
				}
				if v.virtual == nil {
					v.virtual = map[uint32][]virtualImage{}
				}
				v.virtual[pl.ImageID] = append(v.virtual[pl.ImageID], virtualImage{
					id: pl.ID, bmp: bmp, imgW: bmp.Width, imgH: bmp.Height,
					cols: pl.ParamCols, rows: pl.ParamRows, layer: imageLayerOf(pl.Z),
				})
				return
			}
			if !pl.Visible || pl.Width <= 0 || pl.Height <= 0 || pl.SrcW <= 0 || pl.SrcH <= 0 {
				return
			}
			bmp, ok := v.imageBitmap(pl.ImageID)
			if !ok {
				return
			}
			scale := v.renderScale()
			v.images = append(v.images, shownImage{
				bmp: bmp,
				src: gfx.Rect{X: float32(pl.SrcX), Y: float32(pl.SrcY), Width: float32(pl.SrcW), Height: float32(pl.SrcH)},
				x:   float32(pl.Col)*v.cellW + float32(pl.XOffset)/scale,
				y:   float32(pl.Row)*v.cellH + float32(pl.YOffset)/scale,
				w:   float32(pl.Width) / scale, h: float32(pl.Height) / scale,
				z: pl.Z, layer: imageLayerOf(pl.Z),
			})
		})
	}
	for id, c := range v.imageCache {
		if !c.seen {
			delete(v.imageCache, id)
		}
	}
	slices.SortStableFunc(v.images, func(a, b shownImage) int {
		switch {
		case a.z < b.z:
			return -1
		case a.z > b.z:
			return 1
		}
		return 0
	})
}

func (v *View) imageBitmap(id uint32) (gfx.Bitmap, bool) {
	if v.Session == nil {
		return gfx.Bitmap{}, false
	}
	gen := v.Session.ImageGeneration(id)
	if gen == 0 {
		return gfx.Bitmap{}, false
	}
	if c := v.imageCache[id]; c != nil && c.gen == gen {
		c.seen = true
		return c.bmp, true
	}
	// Drop the old generation before copying and decoding the new one so the
	// replacement does not keep both bitmaps alive at the decode peak.
	if v.imageCache != nil {
		delete(v.imageCache, id)
	}
	img, ok := v.Session.Image(id)
	if !ok {
		return gfx.Bitmap{}, false
	}
	bmp, ok := decodeImage(img)
	if !ok {
		return gfx.Bitmap{}, false
	}
	bmp.ID = nextBitmapID.Add(1)
	bmp.Version = 1
	if v.imageCache == nil {
		v.imageCache = map[uint32]*cachedImage{}
	}
	v.imageCache[id] = &cachedImage{gen: gen, bmp: bmp, seen: true}
	v.imageBuilds++
	return bmp, true
}

// decodeImage converts a Kitty image's pixels to premultiplied BGRA, the
// format gfx.Bitmap requires. Ghostty's wire protocol accepts PNG (decoded to
// RGBA) and RGB/RGBA; GrayAlpha/Gray remain covered because vt exposes those
// image formats even though libghostty refuses f=3/f=4.
func decodeImage(img vt.Image) (gfx.Bitmap, bool) {
	w, h := img.Width, img.Height
	if w <= 0 || h <= 0 {
		return gfx.Bitmap{}, false
	}
	stride := w * 4
	pix := make([]byte, stride*h)
	src := img.Pixels
	count := w * h
	set := func(i int, r, g, b, a byte) {
		dst := pix[4*i:]
		if a == 255 {
			dst[0], dst[1], dst[2], dst[3] = b, g, r, 255
			return
		}
		if a == 0 {
			dst[0], dst[1], dst[2], dst[3] = 0, 0, 0, 0
			return
		}
		pm := func(v byte) byte { return byte((uint32(v)*uint32(a) + 127) / 255) }
		dst[0], dst[1], dst[2], dst[3] = pm(b), pm(g), pm(r), a
	}
	switch img.Format {
	case vt.ImageRGBA:
		n := min(count, len(src)/4)
		for i := 0; i < n; i++ {
			p := src[4*i:]
			set(i, p[0], p[1], p[2], p[3])
		}
	case vt.ImageRGB:
		n := min(count, len(src)/3)
		for i := 0; i < n; i++ {
			p := src[3*i:]
			set(i, p[0], p[1], p[2], 255)
		}
	case vt.ImageGrayAlpha:
		n := min(count, len(src)/2)
		for i := 0; i < n; i++ {
			p := src[2*i:]
			set(i, p[0], p[0], p[0], p[1])
		}
	case vt.ImageGray:
		n := min(count, len(src))
		for i := 0; i < n; i++ {
			v := src[i]
			set(i, v, v, v, 255)
		}
	default:
		return gfx.Bitmap{}, false
	}
	return gfx.Bitmap{Pix: pix, Width: w, Height: h, Stride: stride}, true
}

// drawImages draws one z layer of placements, clipped to the terminal grid.
func (v *View) drawImages(c *gfx.Canvas, layer int, grid gfx.Rect) {
	if len(v.images) == 0 && len(v.virtual) == 0 {
		return
	}
	if grid.Width <= 0 || grid.Height <= 0 {
		return
	}
	c.Clip(grid)
	for _, im := range v.images {
		if im.layer != layer {
			continue
		}
		dst := gfx.Rect{X: grid.X + im.x, Y: grid.Y + im.y, Width: im.w, Height: im.h}
		c.DrawBitmapShaded(im.bmp, im.src, dst, 0, v.imageFade())
	}
	v.drawHolders(c, layer, grid)
	c.Unclip()
}
