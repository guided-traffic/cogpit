package fyneui

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guided-traffic/cogpit/internal/model"
)

// TestCrestLetterCentred: every grade's letter sits in the crest's middle across and with the
// middle of its cap height on crestLetterY, at the sizes the badges are drawn at, on a 1× and a
// 2× screen.
func TestCrestLetterCentred(t *testing.T) {
	a := test.NewTempApp(t)
	a.Settings().SetTheme(newTheme(ThemeDark))
	face := a.Settings().Theme().Font(fyne.TextStyle{Bold: true})
	if crestFace(face) == nil {
		t.Fatal("the theme's bold face does not parse")
	}
	for _, px := range []int{16, 18, 32, 36, 64} {
		for _, g := range []model.ImageGrade{model.GradeS, model.GradeA, model.GradeB, model.GradeC, model.GradeD, model.GradeE, model.GradeNA} {
			t.Run(fmt.Sprintf("%s/%d", g, px), func(t *testing.T) {
				key := shieldKey{g: g, w: px, h: px, fill: color.NRGBA{A: 0xff}, ink: color.NRGBA{R: 0xff, A: 0xff}, flat: true, face: face}
				box, ok := inkBox(drawShield(key))
				if !ok {
					t.Fatal("no letter drawn")
				}
				cx := float64(box.Min.X+box.Max.X) / 2
				cy := float64(box.Min.Y+box.Max.Y) / 2
				// The ink's box, whole pixels, is at most half a pixel off its middle on each side.
				if d := cx - float64(px)/2; d < -0.75 || d > 0.75 {
					t.Errorf("letter's middle %.2f px off the crest's across (ink %v)", d, box)
				}
				// C and S overshoot the cap height a little, alike above and below.
				if d := cy - float64(px)*crestLetterY; d < -0.75 || d > 0.75 {
					t.Errorf("letter's middle %.2f px off crestLetterY (ink %v)", d, box)
				}
			})
		}
	}
}

// inkBox is the box of the pixels the letter's red ink reached.
func inkBox(img *image.RGBA) (image.Rectangle, bool) {
	var box image.Rectangle
	found := false
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).R > 0x40 {
				p := image.Rect(x, y, x+1, y+1)
				if found {
					box = box.Union(p)
				} else {
					box, found = p, true
				}
			}
		}
	}
	return box, found
}
