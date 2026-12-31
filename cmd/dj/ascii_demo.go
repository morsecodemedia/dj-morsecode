package main

import "math"

const asciiDemoLoop = 360

// An original night radio station scene. Fixed terrain and surface texture
// anchor the image while fog, beacon light, and rain move at different speeds.
func asciiDemoFrame(step int) asciiFrame {
	frame := make(asciiFrame, asciiFrameBytes)
	phase := 2 * math.Pi * float64(step) / asciiDemoLoop
	beam := 1 + int(53*math.Sin(phase))
	fog := int(42 * math.Sin(phase))
	rain := step * 5
	stationTop := 179
	for x := range asciiFrameWidth {
		far := 170 + int(15*math.Sin(float64(x)/33)+9*math.Sin(float64(x)/14))
		near := 208 + int(9*math.Sin(float64(x)/19)+8*math.Sin(float64(x)/7))
		for y := range asciiFrameHeight {
			texture := ((x*17 ^ y*37 ^ (x*y)>>3) & 15) - 7
			base := 25 + y/7 + texture
			r, g, b := base-5, base+7, base+18
			// Layer a moving fog bank over the far ridge.
			fogBand := 152 + ((x+fog)/5+(x+fog)*(x+fog)/1600)%35
			if absDemo(y-fogBand) < 18 {
				mist := 18 - absDemo(y-fogBand)
				r, g, b = r+mist, g+mist*2, b+mist*2
			}
			if y >= far {
				r, g, b = 22+texture, 49+texture, 62+texture
			}
			if y >= near {
				pavement := (y-near)/5 + texture
				r, g, b = 13+pavement, 25+pavement, 32+pavement
				if absDemo(x-305) < (y-near)*2/3+10 && (x+y)%11 < 7 {
					reflection := max(0, 47-(y-near)/2+texture)
					r, g, b = r+reflection, g+reflection/2, b+reflection/6
				}
			}
			// The station and lattice mast sit between the hills and foreground.
			if x >= 264 && x <= 361 && y >= stationTop && y < 224 {
				r, g, b = 19+texture, 24+texture, 27+texture
				if y < stationTop+5 || (y-182)%8 == 0 {
					r, g, b = 34+texture, 39+texture, 39+texture
				}
				if y >= 193 && y <= 208 && (x%20 >= 4 && x%20 < 16) {
					r, g, b = 184+texture*2, 117+texture*2, 53+texture
				}
			}
			span := (y - 65) / 9
			if y >= 65 && y < stationTop && absDemo(x-310) <= span+2 {
				if absDemo(absDemo(x-310)-span) <= 1 || (x+y*2)%19 <= 2 || y%14 == 0 {
					r, g, b = 16, 23, 28
				}
			}
			// A soft beacon and moving shaft add a warm accent.
			if y < 140 {
				dx, dy := x-310, y-67
				glow := max(0, 46-(dx*dx+dy*dy)/15)
				if absDemo(dx-dy*beam/20) < max(0, dy/4) && dy > 0 {
					glow += max(0, 25-dy/4)
				}
				r, g, b = r+glow*3, g+glow*2, b+glow/2
			}
			// Silhouetted poles and cables give a close layer with crisp edges.
			cable := 121 + (x-102)*(x-102)/900
			if (x > 38 && x < 231 && absDemo(y-cable) < 2) ||
				(absDemo(x-48) < 3 && y >= 103) || (absDemo(x-226) < 2 && y >= 116) {
				r, g, b = 9, 15, 20
			}
			if (x*3+y+rain)%60 <= 1 && (y+step*3+x/17)%45 < 9 {
				r, g, b = r+39, g+49, b+53
			}
			i := (y*asciiFrameWidth + x) * 3
			frame[i], frame[i+1], frame[i+2] = byte(min(255, max(0, r))), byte(min(255, max(0, g))), byte(min(255, max(0, b)))
		}
	}
	return frame
}

func absDemo(n int) int { return max(n, -n) }
