package qr

import (
	"fmt"
	"image"
	"image/color"

	"github.com/makiuchi-d/gozxing"
	gozxqr "github.com/makiuchi-d/gozxing/qrcode"
)

// RenderImage rasterizes a QR module matrix to a grayscale image: each module is
// pxPerModule pixels square, surrounded by a quiet-zone border of `quiet`
// modules. Dark modules are black, everything else white. Used by the encoder's
// decode-back self-test (no external tools needed).
func RenderImage(modules [][]bool, quiet, pxPerModule int) *image.Gray {
	n := len(modules)
	side := (n + 2*quiet) * pxPerModule
	img := image.NewGray(image.Rect(0, 0, side, side))
	for i := range img.Pix {
		img.Pix[i] = 0xff // white background (incl. quiet zone)
	}
	black := color.Gray{Y: 0x00}
	for r := 0; r < n; r++ {
		row := modules[r]
		for c := 0; c < len(row); c++ {
			if !row[c] {
				continue
			}
			x0 := (c + quiet) * pxPerModule
			y0 := (r + quiet) * pxPerModule
			for y := y0; y < y0+pxPerModule; y++ {
				for x := x0; x < x0+pxPerModule; x++ {
					img.SetGray(x, y, black)
				}
			}
		}
	}
	return img
}

// DecodeImage decodes a single QR code from img and returns its text. It tries a
// couple of decoder configurations for robustness on dense symbols.
func DecodeImage(img image.Image) (string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	reader := gozxqr.NewQRCodeReader()
	for _, hints := range []map[gozxing.DecodeHintType]interface{}{
		{gozxing.DecodeHintType_PURE_BARCODE: true, gozxing.DecodeHintType_TRY_HARDER: true},
		{gozxing.DecodeHintType_TRY_HARDER: true},
	} {
		if res, err := reader.Decode(bmp, hints); err == nil {
			return res.GetText(), nil
		}
	}
	return "", fmt.Errorf("qr: decode failed")
}
