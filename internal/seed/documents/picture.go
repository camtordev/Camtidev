package documents

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
)

// Size of the generated pictures.
const (
	pictureWidth  = 240
	pictureHeight = 320
)

// picture returns a plain PNG in base64. The sandbox has no internet, so an address of a picture would show a broken
// one.
func (v *values) picture() string {
	tone := color.RGBA{R: uint8(90 + v.IntN(130)), G: uint8(90 + v.IntN(130)), B: uint8(90 + v.IntN(130)), A: 255}
	img := image.NewPaletted(image.Rect(0, 0, pictureWidth, pictureHeight), color.Palette{tone})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}
