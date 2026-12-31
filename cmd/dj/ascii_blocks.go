package main

import (
	"strconv"
	"strings"
)

type asciiRGB struct{ r, g, b int }

func (c asciiRGB) div(n int) asciiRGB {
	return asciiRGB{(c.r + n/2) / n, (c.g + n/2) / n, (c.b + n/2) / n}
}

func (c asciiRGB) distance(other asciiRGB) int {
	r, g, b := c.r-other.r, c.g-other.g, c.b-other.b
	return r*r + g*g + b*b
}

func asciiBlockCell(samples [4]asciiRGB) (rune, asciiRGB, asciiRGB) {
	// Each mask describes foreground coverage in scan order. The
	// complement gives the same error with foreground and background swapped.
	glyphs := [...]rune{' ', '▘', '▝', '▀', '▖', '▌', '▞', '▛'}
	total := asciiRGB{}
	for _, c := range samples {
		total.r += c.r
		total.g += c.g
		total.b += c.b
	}
	mean := total.div(4)
	best, foreground, background := ' ', asciiRGB{}, mean
	score := 0
	for _, c := range samples {
		score += c.distance(mean)
	}
	for mask := 1; mask < len(glyphs) && score > 0; mask++ {
		var count int
		selected := asciiRGB{}
		for i, c := range samples {
			if mask&(1<<i) != 0 {
				count++
				selected.r += c.r
				selected.g += c.g
				selected.b += c.b
			}
		}
		front := selected.div(count)
		back := (asciiRGB{total.r - selected.r, total.g - selected.g, total.b - selected.b}).div(4 - count)
		cost := 0
		for i, c := range samples {
			if mask&(1<<i) != 0 {
				cost += c.distance(front)
			} else {
				cost += c.distance(back)
			}
		}
		if cost < score {
			best, foreground, background, score = glyphs[mask], front, back, cost
		}
	}
	return best, foreground, background
}

func writeBlockColor(out *strings.Builder, c asciiRGB, last int, mode asciiColorMode, channel string) int {
	var key int
	if mode == asciiIndexed {
		key = asciiCubeIndex(c)
		if key != last {
			out.WriteString("\x1b[" + channel + ";5;")
			out.WriteString(strconv.Itoa(key))
			out.WriteByte('m')
		}
		return key
	}
	// Coalesce close colors for terminal throughput while preserving black
	// and full-strength colors.
	r, g, b := (c.r>>3)*255/31, (c.g>>3)*255/31, (c.b>>3)*255/31
	key = r<<16 | g<<8 | b
	if key != last {
		out.WriteString("\x1b[" + channel + ";2;")
		out.WriteString(strconv.Itoa(r))
		out.WriteByte(';')
		out.WriteString(strconv.Itoa(g))
		out.WriteByte(';')
		out.WriteString(strconv.Itoa(b))
		out.WriteByte('m')
	}
	return key
}

func asciiCubeIndex(c asciiRGB) int {
	cube := func(value int) int {
		if value < 48 {
			return 0
		}
		return min(5, max(1, (value-75)/40+1))
	}
	index := 16 + 36*cube(c.r) + 6*cube(c.g) + cube(c.b)
	// Compare the nearest cube color with the gray ramp. Preserve neutral
	// brightness even on terminals without full RGB.
	level := [...]int{0, 95, 135, 175, 215, 255}
	match := asciiRGB{level[cube(c.r)], level[cube(c.g)], level[cube(c.b)]}
	gray := min(23, max(0, ((c.r+c.g+c.b)/3-8+5)/10))
	v := 8 + gray*10
	if c.distance(asciiRGB{v, v, v}) < c.distance(match) {
		return 232 + gray
	}
	return index
}
