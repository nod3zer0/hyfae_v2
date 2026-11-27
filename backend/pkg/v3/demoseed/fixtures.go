package demoseed

// The demo's media fixtures (the objects feature in the seeded
// showcase): three small deterministic PNGs the scenario attaches to
// posts. Determinism is the whole contract — the same bytes on every
// device mean the same SHA-256, so a post's imeta stamps and the
// demo store's chunk rows always agree, and a re-seeded slot renders
// byte-identically. Generated with the standard library only: no new
// dependency rides a demo fixture.

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// mediaFixture is one generated image: the name acts reference it by
// (@png:<name> for the put's dataBase64, @media:<name> for the
// attachment map), plus the dimensions the imeta tag carries.
type mediaFixture struct {
	name   string
	width  int
	height int
	paint  func(img *image.RGBA)
}

// mediaFixtures is the whole set. Keep the count small: each blob is
// a few KB of base64 in the scenario, and three photographs already
// read as "people post pictures".
var mediaFixtures = []mediaFixture{
	{
		name:   "workshop",
		width:  320,
		height: 240,
		paint: func(img *image.RGBA) {
			// A workbench scene reduced to planes: warm wall,
			// bench top, and tool silhouettes.
			fillRect(img, 0, 0, 320, 150, color.RGBA{R: 0x9a, G: 0x8f, B: 0x7d, A: 0xff})
			fillRect(img, 0, 150, 320, 90, color.RGBA{R: 0x6b, G: 0x57, B: 0x44, A: 0xff})
			for i, x := range []int{40, 110, 180, 250} {
				h := 60 + (i%3)*15
				fillRect(img, x, 150-h, 14, h, color.RGBA{R: 0x3f, G: 0x3a, B: 0x35, A: 0xff})
			}
		},
	},
	{
		name:   "kingfisher",
		width:  320,
		height: 200,
		paint: func(img *image.RGBA) {
			// Water, a fence rail, and one teal bird.
			fillRect(img, 0, 0, 320, 130, color.RGBA{R: 0x74, G: 0xa3, B: 0xb8, A: 0xff})
			fillRect(img, 0, 130, 320, 70, color.RGBA{R: 0x4f, G: 0x7d, B: 0x92, A: 0xff})
			fillRect(img, 0, 118, 320, 10, color.RGBA{R: 0x5c, G: 0x46, B: 0x33, A: 0xff})
			fillEllipse(img, 150, 96, 22, 16, color.RGBA{R: 0x1f, G: 0x8f, B: 0xa8, A: 0xff})
			fillEllipse(img, 176, 100, 10, 8, color.RGBA{R: 0xe8, G: 0xa3, B: 0x3d, A: 0xff})
		},
	},
	{
		name:   "shelf",
		width:  300,
		height: 200,
		paint: func(img *image.RGBA) {
			// A plain wall and one mounted shelf with two books.
			fillRect(img, 0, 0, 300, 200, color.RGBA{R: 0xd9, G: 0xd4, B: 0xc8, A: 0xff})
			fillRect(img, 40, 110, 220, 12, color.RGBA{R: 0x8a, G: 0x6f, B: 0x54, A: 0xff})
			fillRect(img, 70, 74, 14, 36, color.RGBA{R: 0x37, G: 0x5b, B: 0x6b, A: 0xff})
			fillRect(img, 88, 80, 12, 30, color.RGBA{R: 0x7a, G: 0x3b, B: 0x3b, A: 0xff})
			fillRect(img, 220, 60, 10, 50, color.RGBA{R: 0x40, G: 0x40, B: 0x40, A: 0xff})
		},
	},
}

// mediaPNG renders one fixture to PNG bytes.
func mediaPNG(f mediaFixture) []byte {
	img := image.NewRGBA(image.Rect(0, 0, f.width, f.height))
	f.paint(img)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		// Unreachable while the fixtures draw into their own bounds;
		// a panic here is a fixture bug, not a runtime condition.
		panic("demoseed: encode media fixture " + f.name + ": " + err.Error())
	}
	return buf.Bytes()
}

func mediaFixtureByName(name string) (mediaFixture, bool) {
	for _, f := range mediaFixtures {
		if f.name == name {
			return f, true
		}
	}
	return mediaFixture{}, false
}

// mimeOf pins the wire MIME type the imeta tag carries; the bytes are
// always PNG.
const mediaMIME = "image/png"

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	draw.Draw(img, image.Rect(x, y, x+w, y+h), &image.Uniform{C: c}, image.Point{}, draw.Src)
}

func fillEllipse(img *image.RGBA, cx, cy, rx, ry int, c color.RGBA) {
	for dy := -ry; dy <= ry; dy++ {
		for dx := -rx; dx <= rx; dx++ {
			if (dx*dx)/(rx*rx)+(dy*dy)/(ry*ry) <= 1 {
				img.Set(cx+dx, cy+dy, c)
			}
		}
	}
}
