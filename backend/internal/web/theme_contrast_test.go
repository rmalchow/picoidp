package web

import (
	"math"
	"testing"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The shades idp.css derives from an accent with color-mix() (login-theming design.md
// Decision 7), recomputed here. color-mix(in srgb, A p%, B) mixes the gamma-encoded channels.
type rgbf [3]float64

func mix(a rgbf, p float64, b rgbf) rgbf {
	return rgbf{a[0]*p + b[0]*(1-p), a[1]*p + b[1]*(1-p), a[2]*p + b[2]*(1-p)}
}

func lum(c rgbf) float64 {
	var l [3]float64
	for i, v := range c {
		s := v / 255
		if s <= 0.04045 {
			l[i] = s / 12.92
		} else {
			l[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

func ratio(a, b rgbf) float64 { return directory.Contrast(lum(a), lum(b)) }

var (
	white       = rgbf{255, 255, 255}
	black       = rgbf{0, 0, 0}
	darkSurface = rgbf{0x16, 0x1a, 0x20} // --color-surface in dark mode
)

// shades are the colours of body.accent for accent a.
func lightOnSubtle(a rgbf) (text, bg rgbf) { return mix(a, 0.8, black), mix(a, 0.1, white) }
func darkLink(a rgbf) rgbf                 { return mix(a, 0.45, white) }
func darkOnSubtle(a rgbf) (text, bg rgbf)  { return darkLink(a), mix(a, 0.22, darkSurface) }

// TestDerivedContrast guards Decision 7's percentages: over accents the API accepts, accent text
// on the accent's tint and the dark-mode link colour stay at 4.5:1 or more.
func TestDerivedContrast(t *testing.T) {
	worstLight, worstDark, worstLink := 21.0, 21.0, 21.0
	var grid []int
	for v := 0; v < 256; v += 5 {
		grid = append(grid, v)
	}
	grid = append(grid, 255)
	check := func(c [3]uint8) {
		if directory.ContrastWithWhite(c) < directory.MinAccentContrast {
			return
		}
		a := rgbf{float64(c[0]), float64(c[1]), float64(c[2])}
		worstLight = min(worstLight, ratio(lightOnSubtle(a)))
		worstDark = min(worstDark, ratio(darkOnSubtle(a)))
		worstLink = min(worstLink, ratio(darkLink(a), darkSurface))
	}
	for _, r := range grid {
		for _, g := range grid {
			for _, b := range grid {
				check([3]uint8{uint8(r), uint8(g), uint8(b)})
			}
		}
	}
	check([3]uint8{0xed, 0x09, 0x24}) // the light-mode worst case named in design.md
	if worstLight < 4.5 || worstDark < 4.5 || worstLink < 4.5 {
		t.Errorf("worst contrast: light %.2f, dark %.2f, dark link %.2f", worstLight, worstDark, worstLink)
	}
	t.Logf("worst contrast: light %.2f, dark %.2f, dark link %.2f", worstLight, worstDark, worstLink)

	// The first draft drew the accent itself on its tint: below 4.5:1 for these accepted accents.
	for hex, want := range map[string]float64{"#c2410c": 4.48, "#767676": 4.02} {
		c, _ := directory.ParseAccent(hex)
		a := rgbf{float64(c[0]), float64(c[1]), float64(c[2])}
		if got := ratio(a, mix(a, 0.1, white)); math.Abs(got-want) > 0.02 || got >= 4.5 {
			t.Errorf("%s on its tint: %.3f, want about %.2f", hex, got, want)
		}
	}
}
