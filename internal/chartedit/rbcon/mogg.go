package rbcon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
)

// ErrEncrypted says a mogg's audio is encrypted. The editor never decrypts it.
var ErrEncrypted = errors.New("the audio is encrypted")

// MoggOgg is the Ogg Vorbis audio inside a .mogg. A mogg starts with its version and the offset of the
// Ogg data; only version 10 is plain Ogg. Every other version (240 is YARG's own) is encrypted, and is
// ErrEncrypted.
func MoggOgg(mogg []byte) ([]byte, error) {
	if len(mogg) < 8 {
		return nil, errors.New("the mogg file is too short")
	}
	if v := binary.LittleEndian.Uint32(mogg); v != 10 {
		return nil, ErrEncrypted
	}
	off := int(binary.LittleEndian.Uint32(mogg[4:]))
	if off < 8 || off+4 > len(mogg) || !bytes.Equal(mogg[off:off+4], []byte("OggS")) {
		return nil, errors.New("the mogg file has no Ogg audio where it says")
	}
	return mogg[off:], nil
}

// ArtPNG turns Rock Band album art (gen/<name>_keep.png_xbox: a 32-byte header, then DXT1 or DXT5
// blocks, read the way YARGImage.TransferDXT reads it) into a PNG. Art it can't read is nil.
func ArtPNG(b []byte) []byte {
	if len(b) < 32 {
		return nil
	}
	dxt1 := b[1] == 4 && binary.LittleEndian.Uint32(b[2:]) == 8
	w := int(int16(binary.LittleEndian.Uint16(b[7:])))
	h := int(int16(binary.LittleEndian.Uint16(b[9:])))
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return nil
	}
	size := 16
	if dxt1 {
		size = 8
	}
	bw, bh := (w+3)/4, (h+3)/4
	data := b[32:]
	if len(data) < bw*bh*size {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for by := 0; by < bh; by++ {
		for bx := 0; bx < bw; bx++ {
			blk := data[(by*bw+bx)*size:]
			var alpha [16]uint8
			for i := range alpha {
				alpha[i] = 255
			}
			if !dxt1 {
				alpha = dxt5Alpha(blk[:8])
				blk = blk[8:]
			}
			cols := dxtColors(blk[:8], dxt1)
			idx := binary.LittleEndian.Uint32(blk[4:])
			for i := 0; i < 16; i++ {
				x, y := bx*4+i%4, by*4+i/4
				if x >= w || y >= h {
					continue
				}
				c := cols[(idx>>(2*i))&3]
				if !dxt1 {
					c.A = alpha[i]
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return nil
	}
	return out.Bytes()
}

func rgb565(v uint16) color.NRGBA {
	r, g, b := uint8(v>>11&31), uint8(v>>5&63), uint8(v&31)
	return color.NRGBA{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255}
}

func mix(a, b color.NRGBA, wa, wb, d int) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8((int(x)*wa + int(y)*wb) / d) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func dxtColors(b []byte, dxt1 bool) [4]color.NRGBA {
	v0, v1 := binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint16(b[2:])
	c0, c1 := rgb565(v0), rgb565(v1)
	if v0 > v1 || !dxt1 {
		return [4]color.NRGBA{c0, c1, mix(c0, c1, 2, 1, 3), mix(c0, c1, 1, 2, 3)}
	}
	return [4]color.NRGBA{c0, c1, mix(c0, c1, 1, 1, 2), {}}
}

func dxt5Alpha(b []byte) [16]uint8 {
	a0, a1 := int(b[0]), int(b[1])
	var t [8]int
	t[0], t[1] = a0, a1
	if a0 > a1 {
		for i := 1; i <= 6; i++ {
			t[i+1] = ((7-i)*a0 + i*a1) / 7
		}
	} else {
		for i := 1; i <= 4; i++ {
			t[i+1] = ((5-i)*a0 + i*a1) / 5
		}
		t[6], t[7] = 0, 255
	}
	var bits uint64
	for i := 0; i < 6; i++ {
		bits |= uint64(b[2+i]) << (8 * i)
	}
	var out [16]uint8
	for i := range out {
		out[i] = uint8(t[bits>>(3*i)&7])
	}
	return out
}
