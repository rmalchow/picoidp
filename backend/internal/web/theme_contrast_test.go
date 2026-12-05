package web

import "testing"

// TestDerivedContrast guards accent-any-colour Decision 1 over every accent (a 5-unit grid): the
// text on the fill and on the hovered fill, and both text shades against the backgrounds they
// sit on, reach 4.5:1; so does the dark scheme's button text (#0e1116) on its fill. The tints
// are mixed unrounded, as the browser mixes them.
func TestDerivedContrast(t *testing.T) {
	var grid []float64
	for v := 0.0; v < 256; v += 5 {
		grid = append(grid, v)
	}
	grid = append(grid, 255)
	inverse := colour{0x0e, 0x11, 0x16}
	worst := 21.0
	for _, r := range grid {
		for _, g := range grid {
			for _, b := range grid {
				a := colour{r, g, b}
				d := deriveAccent([3]uint8{uint8(r), uint8(g), uint8(b)})
				for _, c := range []float64{
					contrast(d.on, a), contrast(d.on, d.hover),
					contrast(d.text, white), contrast(d.text, hoverRow), contrast(d.text, mix(a, 10, white)),
					contrast(d.textDark, darkSurface), contrast(d.textDark, hoverRowDark), contrast(d.textDark, mix(a, 22, darkSurface)),
					contrast(inverse, d.textDark),
				} {
					if c < minTextContrast {
						t.Fatalf("accent %v: %+v has a contrast of %.3f", a, d, c)
					}
					worst = min(worst, c)
				}
			}
		}
	}
	t.Logf("worst contrast %.3f", worst)
}
