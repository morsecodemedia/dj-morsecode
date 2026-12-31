package main

import (
	"math"
	"strconv"
	"strings"
)

type asciiColorMode uint8

const (
	asciiMono asciiColorMode = iota
	asciiIndexed
	asciiTrueColor
)

func asciiTerminalColor(term, colorTerm string) asciiColorMode {
	if term == "" || term == "dumb" {
		return asciiMono
	}
	switch strings.ToLower(colorTerm) {
	case "truecolor", "24bit":
		return asciiTrueColor
	}
	if strings.Contains(term, "direct") {
		return asciiTrueColor
	}
	if strings.Contains(term, "256color") {
		return asciiIndexed
	}
	return asciiMono
}

type asciiCell struct {
	colors          [4]asciiRGB
	luma            [4]int
	r, g, b, weight int
}

func sampleASCIICell(frame asciiFrame, stride, x0, y0, x1, y1 int) asciiCell {
	var cell asciiCell
	var samples [4]int
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			i := (y*stride + x) * 3
			r, g, b := int(frame[i]), int(frame[i+1]), int(frame[i+2])
			luma := (54*r + 183*g + 19*b + 128) >> 8
			quadrant := (y-y0)*2/(y1-y0)*2 + (x-x0)*2/(x1-x0)
			cell.luma[quadrant] += luma
			cell.colors[quadrant].r += r
			cell.colors[quadrant].g += g
			cell.colors[quadrant].b += b
			samples[quadrant]++
			// Highlights carry more influence so a narrow colored light
			// retains its hue against a dark background.
			w := 16 + luma
			cell.r += r * w
			cell.g += g * w
			cell.b += b * w
			cell.weight += w
		}
	}
	for i, count := range samples {
		cell.luma[i] /= count
		cell.colors[i] = cell.colors[i].div(count)
	}
	return cell
}

func asciiGlyph(luma [4]int) byte {
	mean := (luma[0] + luma[1] + luma[2] + luma[3] + 2) / 4
	low, high := min(luma[0], luma[1], luma[2], luma[3]), max(luma[0], luma[1], luma[2], luma[3])
	// Reserve contour glyphs for strong edges. Quadrant averages keep
	// isolated bright pixels from making lines flicker frame to frame.
	if high-low >= 65 && mean >= 25 && mean <= 210 {
		x := (luma[1] + luma[3]) - (luma[0] + luma[2])
		y := (luma[2] + luma[3]) - (luma[0] + luma[1])
		ax, ay := max(x, -x), max(y, -y)
		switch {
		case ax >= 75 && ax >= 2*ay:
			return '|'
		case ay >= 75 && ay >= 2*ax:
			return '-'
		case ax >= 45 && ay >= 45:
			if (x < 0) == (y < 0) {
				return '/'
			}
			return '\\'
		}
	}
	return asciiToneGlyphs[mean]
}

// Approximate stroke coverage measured in the same cell with Menlo Bold.
// The lookup preserves tonal order even when glyphs have unequal ink coverage.
var asciiToneGlyphs = func() [256]byte {
	const glyphs = " `.',:_-\"^;!/+|>)(=?c[*lv7Ttzfs}xi1JYjCnu%oIFy2we43a5VhPSX$ZAmGE96pdUO8KH#&D0RgQNWB@"
	coverage := [...]int{0, 25, 29, 34, 44, 58, 59, 66, 68, 70, 75, 79, 93, 107, 108, 112, 114, 114, 117, 121, 129, 132, 133, 135, 139, 142, 143, 145, 146, 149, 149, 150, 151, 151, 154, 155, 158, 158, 161, 161, 162, 164, 164, 169, 170, 175, 176, 179, 180, 181, 183, 184, 186, 187, 189, 190, 192, 195, 198, 198, 200, 200, 206, 207, 208, 208, 209, 209, 210, 216, 217, 218, 218, 219, 222, 224, 228, 230, 232, 234, 235, 242, 244, 255}
	var table [256]byte
	index := 0
	for shade := range table {
		// Slightly lift midtones, leaving the darkest regions empty.
		target := int(math.Round(255 * math.Pow(float64(shade)/255, .84)))
		for index < len(coverage)-1 && 2*target > coverage[index]+coverage[index+1] {
			index++
		}
		table[shade] = glyphs[index]
	}
	return table
}()

func renderTerminalFrame(frame asciiFrame, sourceWidth, sourceHeight, columns, rows int, mode asciiColorMode, blocks bool) string {
	if sourceWidth < 2 || sourceHeight < 2 || len(frame) != sourceWidth*sourceHeight*3 || columns < 1 || rows < 1 {
		return ""
	}
	// Keep at least a 2×2 source footprint per cell for orientation.
	// Typical terminal cells are about twice as tall as they are wide.
	columns = min(columns, sourceWidth/2)
	rows = min(rows, sourceHeight/2)
	width := min(columns, max(1, (rows*sourceWidth*2+sourceHeight/2)/sourceHeight))
	height := min(rows, max(1, (width*sourceHeight+sourceWidth)/(sourceWidth*2)))
	var out strings.Builder
	out.Grow(width*height + height)
	last, background := -1, -1
	blocks = blocks && mode != asciiMono
	for y := range height {
		for x := range width {
			cell := sampleASCIICell(frame, sourceWidth, x*sourceWidth/width, y*sourceHeight/height,
				(x+1)*sourceWidth/width, (y+1)*sourceHeight/height)
			if blocks {
				glyph, front, back := asciiBlockCell(cell.colors)
				background = writeBlockColor(&out, back, background, mode, "48")
				if glyph != ' ' {
					last = writeBlockColor(&out, front, last, mode, "38")
				}
				out.WriteRune(glyph)
				continue
			}
			glyph := asciiGlyph(cell.luma)
			if mode != asciiMono && glyph != ' ' {
				last = writeASCIIColor(&out, cell, last, mode)
			}
			out.WriteByte(glyph)
		}
		if blocks {
			out.WriteString("\x1b[39;49m")
			last, background = -1, -1
		} else if mode != asciiMono && last >= 0 {
			out.WriteString("\x1b[39m")
			last = -1
		}
		if y+1 < height {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func writeASCIIColor(out *strings.Builder, cell asciiCell, last int, mode asciiColorMode) int {
	r, g, b := cell.r/cell.weight, cell.g/cell.weight, cell.b/cell.weight
	high := max(r, g, b)
	// Ink coverage supplies the luminance cue. Raising the text color
	// by a common factor keeps dark colored strokes legible without
	// shifting the hue or turning neutral objects into terminal defaults.
	if high > 0 && high < 184 {
		r, g, b = r*184/high, g*184/high, b*184/high
	}
	if mode == asciiIndexed {
		index := asciiCubeIndex(asciiRGB{r, g, b})
		if index != last {
			out.WriteString("\x1b[38;5;")
			out.WriteString(strconv.Itoa(index))
			out.WriteByte('m')
		}
		return index
	}
	// Quantize subtly to coalesce neighboring escape sequences.
	r, g, b = r&248, g&248, b&248
	key := r<<16 | g<<8 | b
	if key != last {
		out.WriteString("\x1b[38;2;")
		out.WriteString(strconv.Itoa(r))
		out.WriteByte(';')
		out.WriteString(strconv.Itoa(g))
		out.WriteByte(';')
		out.WriteString(strconv.Itoa(b))
		out.WriteByte('m')
	}
	return key
}
