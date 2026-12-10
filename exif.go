package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"time"
)

// readExif returns orientation (1..8, 0 if unknown) and DateTimeOriginal from a JPEG.
func readExif(b []byte) (orient int, taken time.Time) {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return
	}
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return
		}
		marker := b[i+1]
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xDA || i+2+size > len(b) {
			return
		}
		if marker == 0xE1 && size > 8 && bytes.HasPrefix(b[i+4:], []byte("Exif\x00\x00")) {
			return parseTiff(b[i+10 : i+2+size])
		}
		i += 2 + size
	}
	return
}

func parseTiff(t []byte) (orient int, taken time.Time) {
	if len(t) < 8 {
		return
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if t[0] == 'M' {
		bo = binary.BigEndian
	}
	u16 := func(o int) int { return int(bo.Uint16(t[o:])) }
	u32 := func(o int) int { return int(bo.Uint32(t[o:])) }
	var walk func(off int, depth int)
	walk = func(off int, depth int) {
		if depth > 2 || off <= 0 || off+2 > len(t) {
			return
		}
		n := u16(off)
		for k := 0; k < n; k++ {
			e := off + 2 + k*12
			if e+12 > len(t) {
				return
			}
			tag := u16(e)
			switch tag {
			case 0x0112:
				orient = u16(e + 8)
			case 0x8769: // Exif sub-IFD
				walk(u32(e+8), depth+1)
			case 0x9003: // DateTimeOriginal "YYYY:MM:DD HH:MM:SS"
				vo := u32(e + 8)
				if vo+19 <= len(t) {
					taken, _ = time.ParseInLocation("2006:01:02 15:04:05", string(t[vo:vo+19]), time.Local)
				}
			}
		}
	}
	walk(u32(4), 0)
	return
}

// applyOrientation rotates/flips img per EXIF orientation.
func applyOrientation(src image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
