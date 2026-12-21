package avatar

import (
	"math"
	"strings"
)

// Flag faces: a person may wear a pride flag on their mask instead of the
// gender colour (docs/design/gender-and-pride.md). The flag is carved from
// the mask's own facets, the "Chevron" the owner picked: each facet takes
// one whole stripe colour, in bands that bend in a V around the eyes, and
// keeps its shading, so the flag reads as part of the mask, not a sticker.

// flagPrefix marks a flag in the gender place of a face's address
// (/avatar/v3/flag-trans/maya), so a face with a flag is a different
// image, cached apart, and the address says no more than the face shows.
const flagPrefix = "flag-"

// flagStripes are the flags' stripes, top to bottom, as the research lists
// them (docs/research/gender-and-orientation.md). The bisexual flag's
// stripes are 2:1:2, so pink and blue are listed twice.
var flagStripes = map[string][]string{
	"rainbow":     {"#E40303", "#FF8C00", "#FFED00", "#008026", "#004DFF", "#750787"},
	"trans":       {"#5BCEFA", "#F5A9B8", "#FFFFFF", "#F5A9B8", "#5BCEFA"},
	"bi":          {"#D60270", "#D60270", "#9B4F96", "#0038A8", "#0038A8"},
	"pan":         {"#FF218C", "#FFD800", "#21B1FF"},
	"lesbian":     {"#D52D00", "#FF9A56", "#FFFFFF", "#D362A4", "#A30262"},
	"gay":         {"#078D70", "#26CEAA", "#98E8C1", "#FFFFFF", "#7BADE2", "#5049CC", "#3D1A78"},
	"nonbinary":   {"#FCF434", "#FFFFFF", "#9C59D1", "#2C2C2C"},
	"ace":         {"#000000", "#A3A3A3", "#FFFFFF", "#800080"},
	"aro":         {"#3DA542", "#A7D379", "#FFFFFF", "#A9A9A9", "#000000"},
	"genderqueer": {"#B57EDC", "#FFFFFF", "#4A8123"},
	"genderfluid": {"#FF76A4", "#FFFFFF", "#C011D7", "#000000", "#2F3CBE"},
	"agender":     {"#000000", "#BCC4C7", "#FFFFFF", "#B7F684", "#FFFFFF", "#BCC4C7", "#000000"},
	"bigender":    {"#C479A2", "#EDA5CD", "#D6C7E8", "#FFFFFF", "#9AC7E8", "#6D82D1"},
}

// flagOf is the flag named by a face address's gender place, or "".
func flagOf(key string) string {
	flag, ok := strings.CutPrefix(key, flagPrefix)
	if _, known := flagStripes[flag]; !ok || !known {
		return ""
	}
	return flag
}

// flagShade darkens or lightens a stripe by the facet's tone, as the
// gender ramp does, but by less, so the stripe's colour stays its own.
var flagShade = [6]struct {
	toward string
	by     float64
}{{sceneInk, 0.40}, {sceneInk, 0.26}, {sceneInk, 0.12}, {"", 0}, {"#FFFFFF", 0.12}, {"#FFFFFF", 0.24}}

// flagTrim outlines a flag mask in off-white, so a mask whose edge stripe
// is dark still has a shape on the near-black scene.
const (
	flagTrim        = "#F2EEE6"
	flagTrimOpacity = "0.8"
)

// visible lifts a stripe colour until it stands 3:1 against the scene
// (WCAG 1.4.11): the rainbow's violet, bi blue and ace black would vanish
// on it. A colour that is already visible is kept exactly.
func visible(colour string) string {
	base := colour
	if r := rgbOf(colour); r[0]+r[1]+r[2] <= 30 {
		base = "#3A3A40" // black has no hue to keep; start from a grey
	}
	c := colour
	for t := 0.0; contrast(c, sceneBg) < 3 && t < 1; {
		t += 0.05
		c = mix(base, "#FFFFFF", t)
	}
	return c
}

func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func luminance(colour string) float64 {
	c := rgbOf(colour)
	var sum float64
	for i, w := range [3]float64{0.2126, 0.7152, 0.0722} {
		v := c[i] / 255
		if v <= 0.03928 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		sum += w * v
	}
	return sum
}

// colouredPath is the facets of one colour, as path data.
type colouredPath struct{ colour, d string }

// chevronFacets paints both halves of the mask with stripes: a facet's
// band is where its centre falls along a V (lower in the middle, rising
// to the sides), from the top of the mask to the bottom.
func chevronFacets(halves [2]halfMask, stripes []string) []colouredPath {
	type placed struct {
		t   facet
		key float64
	}
	var all []placed
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, h := range halves {
		for _, group := range [][]facet{h.face, h.ears} {
			for _, t := range group {
				cx, cy := (t[0][0]+t[1][0]+t[2][0])/3, (t[0][1]+t[1][1]+t[2][1])/3
				key := cy - 0.55*math.Abs(cx-sceneCX)
				lo, hi = min(lo, key), max(hi, key)
				all = append(all, placed{t, key})
			}
		}
	}
	lifted := make([]string, len(stripes))
	for i, s := range stripes {
		lifted[i] = visible(s)
	}
	byColour := map[string]*pathData{}
	var order []string
	for _, p := range all {
		band := min(len(stripes)-1, int((p.key-lo)/(hi-lo+1e-9)*float64(len(stripes))))
		colour := lifted[band]
		if s := flagShade[toneOf(facetBrightness(p.t))]; s.toward != "" {
			colour = mix(colour, s.toward, s.by)
		}
		d, ok := byColour[colour]
		if !ok {
			d = &pathData{}
			byColour[colour] = d
			order = append(order, colour)
		}
		writeFacet(d, p.t, 0, 0)
	}
	out := make([]colouredPath, 0, len(order))
	for _, colour := range order {
		out = append(out, colouredPath{colour, byColour[colour].String()})
	}
	return out
}
