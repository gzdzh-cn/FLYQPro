package clip

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestClipboardDIB(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	im.SetNRGBA(0, 0, color.NRGBA{R: 100, G: 8, B: 200, A: 128})
	im.SetNRGBA(2, 1, color.NRGBA{R: 18, G: 123, B: 21, A: 255})
	b, err := readDIB(dib(im))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := PNG(im)
	if !bytes.Equal(b, want) {
		t.Fatal("pixel data or orientation lost")
	}
	for _, bad := range [][]byte{nil, make([]byte, 40), dib(im)[:124]} {
		if _, err := readDIB(bad); err == nil {
			t.Fatal("accepted invalid image")
		}
	}
}
func TestClipboardDIB24(t *testing.T) {
	b := make([]byte, 44)
	le.PutUint32(b, 40)
	le.PutUint32(b[4:], 1)
	le.PutUint32(b[8:], 1)
	b[12] = 1
	b[14] = 24
	b[42] = 255
	out, err := readDIB(b)
	if err != nil {
		t.Fatal(err)
	}
	im, _, err := Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := im.At(0, 0).RGBA()
	if r != 65535 {
		t.Fatal("bad BGR")
	}
}
