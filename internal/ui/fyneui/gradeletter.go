package fyneui

import (
	"image"
	"math"
	"sync"

	"fyne.io/fyne/v2"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// A crest's letter is drawn from the outlines of the theme's bold face into the crest's image
// (drawShield): centred across on the ink of its glyphs, and up and down on the middle of the
// face's cap height, so every grade's letter sits on the same line and in the crest's middle.

// crestFaces holds the parsed faces by their resource's name; a face that does not parse is nil.
var crestFaces = struct {
	sync.Mutex
	m map[string]*sfnt.Font
}{m: map[string]*sfnt.Font{}}

func crestFace(res fyne.Resource) *sfnt.Font {
	if res == nil {
		return nil
	}
	crestFaces.Lock()
	defer crestFaces.Unlock()
	if f, ok := crestFaces.m[res.Name()]; ok {
		return f
	}
	f, err := sfnt.Parse(res.Content())
	if err != nil {
		f = nil
	}
	crestFaces.m[res.Name()] = f
	return f
}

// drawCrestLetter draws the grade's letter into a crest's image at k pixels per unit of the
// crest's box; N/A smaller (crestNASize).
func drawCrestLetter(img *image.RGBA, key shieldKey, k float64) {
	text := key.g.String()
	f := crestFace(key.face)
	if text == "" || f == nil {
		return
	}
	px := 100 * k * crestLetterSize
	if text == "N/A" {
		px *= crestNASize
	}
	ppem := fixed.Int26_6(math.Round(px * 64))
	var buf sfnt.Buffer
	m, err := f.Metrics(&buf, ppem, font.HintingNone)
	if err != nil {
		return
	}
	capHeight := float64(m.CapHeight) / 64
	if capHeight <= 0 {
		capHeight = 0.7 * px
	}

	type placed struct {
		segs sfnt.Segments
		x    float64
	}
	var glyphs []placed
	var pen float64
	minX, maxX := math.Inf(1), math.Inf(-1)
	prev := sfnt.GlyphIndex(0)
	for i, r := range text {
		gi, err := f.GlyphIndex(&buf, r)
		if err != nil || gi == 0 {
			return
		}
		if i > 0 {
			if kern, err := f.Kern(&buf, prev, gi, ppem, font.HintingNone); err == nil {
				pen += float64(kern) / 64
			}
		}
		segs, err := f.LoadGlyph(&buf, gi, ppem, nil)
		if err != nil {
			return
		}
		segs = append(sfnt.Segments(nil), segs...) // the buffer is reused by the next glyph
		for _, s := range segs {
			for _, p := range s.Args[:segArgs(s.Op)] {
				x := pen + float64(p.X)/64
				minX, maxX = min(minX, x), max(maxX, x)
			}
		}
		glyphs = append(glyphs, placed{segs: segs, x: pen})
		adv, err := f.GlyphAdvance(&buf, gi, ppem, font.HintingNone)
		if err != nil {
			return
		}
		pen += float64(adv) / 64
		prev = gi
	}
	if math.IsInf(minX, 0) {
		return
	}

	// The ink's middle on the crest's middle; the cap height's middle on crestLetterY.
	dx := 50*k - (minX+maxX)/2
	dy := 100*k*crestLetterY + capHeight/2

	scan := rasterx.NewScannerGV(key.w, key.h, img, img.Bounds())
	scan.SetColor(key.ink)
	fl := rasterx.NewFiller(key.w, key.h, scan)
	fl.SetWinding(true) // a face's contours wind non-zero
	pt := func(g placed, p fixed.Point26_6) fixed.Point26_6 {
		return rasterx.ToFixedP(dx+g.x+float64(p.X)/64, dy+float64(p.Y)/64)
	}
	for _, g := range glyphs {
		open := false
		for _, s := range g.segs {
			switch s.Op {
			case sfnt.SegmentOpMoveTo:
				if open {
					fl.Stop(true)
				}
				fl.Start(pt(g, s.Args[0]))
				open = true
			case sfnt.SegmentOpLineTo:
				fl.Line(pt(g, s.Args[0]))
			case sfnt.SegmentOpQuadTo:
				fl.QuadBezier(pt(g, s.Args[0]), pt(g, s.Args[1]))
			case sfnt.SegmentOpCubeTo:
				fl.CubeBezier(pt(g, s.Args[0]), pt(g, s.Args[1]), pt(g, s.Args[2]))
			}
		}
		if open {
			fl.Stop(true)
		}
	}
	fl.Draw()
}

// segArgs is the number of points a segment carries.
func segArgs(op sfnt.SegmentOp) int {
	switch op {
	case sfnt.SegmentOpQuadTo:
		return 2
	case sfnt.SegmentOpCubeTo:
		return 3
	}
	return 1
}
