package clip

import (
	"bytes"
	"encoding/binary"
	"golang.org/x/image/bmp"
	"image"
	"image/color"
)

var le = binary.LittleEndian

// BITMAPV5HEADER, bottom-up BGRA with explicit alpha and sRGB.
func dib(im image.Image) []byte {
	r := im.Bounds()
	w, h := r.Dx(), r.Dy()
	b := make([]byte, 124+w*h*4)
	for offset, value := range map[int]uint32{0: 124, 4: uint32(w), 8: uint32(h), 12: 0x00200001, 16: 3, 20: uint32(4 * w * h), 40: 0xff0000, 44: 0xff00, 48: 0xff, 52: 0xff000000, 56: 0x73524742, 108: 4} {
		le.PutUint32(b[offset:], value)
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(im.At(x+r.Min.X, y+r.Min.Y)).(color.NRGBA)
			i := 124 + ((h-y-1)*w+x)*4
			b[i], b[i+1], b[i+2], b[i+3] = c.B, c.G, c.R, c.A
		}
	}
	return b
}

func readDIB(b []byte) ([]byte, error) {
	if len(b) < 40 {
		return nil, invalid
	}
	header := int(le.Uint32(b))
	w := int(int32(le.Uint32(b[4:])))
	h := int(int32(le.Uint32(b[8:])))
	top := h < 0
	if top {
		h = -h
	}
	if header < 40 || header > len(b) || w < 1 || h < 1 || w > maxPixels/h {
		return nil, invalid
	}
	depth := le.Uint16(b[14:])
	compression := le.Uint32(b[16:])
	start := header
	if compression == 3 && header == 40 {
		start += 12
	}
	if depth == 32 && (compression == 0 || compression == 3) {
		if len(b)-start < 4*w*h {
			return nil, invalid
		}
		im := image.NewNRGBA(image.Rect(0, 0, w, h))
		alpha := header >= 108 && le.Uint32(b[52:]) == 0xff000000
		for y := 0; y < h; y++ {
			sy := h - y - 1
			if top {
				sy = y
			}
			for x := 0; x < w; x++ {
				i := start + (sy*w+x)*4
				a := byte(255)
				if alpha {
					a = b[i+3]
				}
				im.SetNRGBA(x, y, color.NRGBA{R: b[i+2], G: b[i+1], B: b[i], A: a})
			}
		}
		return PNG(im)
	}
	if depth != 24 || compression != 0 {
		return nil, invalid
	}
	file := make([]byte, 14+len(b))
	copy(file, "BM")
	le.PutUint32(file[2:], uint32(len(file)))
	le.PutUint32(file[10:], uint32(14+start))
	copy(file[14:], b)
	im, err := bmp.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, invalid
	}
	return PNG(im)
}
