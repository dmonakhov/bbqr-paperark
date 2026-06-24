package qr

import (
	"image"
	"testing"
)

func TestRenderDecodeRoundTrip(t *testing.T) {
	// A BBQr-shaped alphanumeric payload that fits even version 1 (cap 25 at L).
	const line = "B$2B0100MFRGGZDFMZTWQ2LK"
	for _, v := range []int{1, 5, 10, 18, 20, 25} {
		m, err := Encode(line, v)
		if err != nil {
			t.Fatalf("v%d encode: %v", v, err)
		}
		got, err := DecodeImage(RenderImage(m, 4, 8))
		if err != nil {
			t.Errorf("v%d decode: %v", v, err)
			continue
		}
		if got != line {
			t.Errorf("v%d round-trip: got %q want %q", v, got, line)
		}
	}
}

func TestDecodeBlankFails(t *testing.T) {
	white := image.NewGray(image.Rect(0, 0, 100, 100))
	for i := range white.Pix {
		white.Pix[i] = 0xff
	}
	if _, err := DecodeImage(white); err == nil {
		t.Error("decoding a blank image should fail")
	}
}

func TestRenderImageDimensions(t *testing.T) {
	m, err := Encode("B$2B0100MFRGGZDFMZTWQ2LK", 1)
	if err != nil {
		t.Fatal(err)
	}
	img := RenderImage(m, 4, 8)
	want := (Size(1) + 2*4) * 8 // (21 + 8 quiet) * 8 px
	b := img.Bounds()
	if b.Dx() != want || b.Dy() != want {
		t.Errorf("image %dx%d, want %dx%d", b.Dx(), b.Dy(), want, want)
	}
}
