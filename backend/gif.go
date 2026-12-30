package main

import (
	"bytes"
	"encoding/binary"
	"image/gif"
)

const maxGIFFrames = 240
const maxGIFPixels = 64_000_000

// DecodeAll allocates an image per frame; first walk the block envelope,
// counting whole compositing canvases even for tiny frame rectangles.
// Skip compressed data by its declared sub-block lengths, never by scanning
// for a separator byte inside an image, palette or extension.
func gifFrames(data []byte) int {
	if len(data) < 13 || !(string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return 0
	}
	word := func(b []byte) int { return int(binary.LittleEndian.Uint16(b)) }
	width, height := word(data[6:]), word(data[8:])
	if width < 1 || width > 4096 || height < 1 || height > 4096 {
		return 0
	}
	limit := min(maxGIFFrames, maxGIFPixels/(width*height))
	palette := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (1 + (flags & 7))
	}
	pos := 13 + palette(data[10])
	frames := 0
	for pos < len(data) {
		kind := data[pos]
		pos++
		switch kind {
		case 0x3b:
			if pos != len(data) {
				return 0
			}
			return frames
		case 0x21:
			pos++ // extension label
		case 0x2c:
			frames++
			if frames > limit || pos+9 > len(data) {
				return 0
			}
			desc := data[pos:]
			x, y, w, h := word(desc), word(desc[2:]), word(desc[4:]), word(desc[6:])
			if w == 0 || h == 0 || w+x > width || h+y > height {
				return 0
			}
			pos += 9 + palette(desc[8]) + 1 // descriptor, palette, LZW code size
		default:
			return 0
		}
		for {
			if pos >= len(data) {
				return 0
			}
			n := int(data[pos])
			pos++
			if n == 0 {
				break
			}
			pos += n
		}
	}
	return 0
}
func validGIF(data []byte) bool {
	n := gifFrames(data)
	if n == 0 {
		return false
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	return err == nil && len(g.Image) == n
}
