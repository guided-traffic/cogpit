package fyneui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// selBracket makes a bracket head's label selectable as selLine makes a textLine (selection.go): a
// drag selects, a double click selects a word, ⌘C (Ctrl+C) copies. The head draws the label and its
// line; selBracket adds the selection beneath the label and the mouse handling, so that tests and
// layouts still see a bracketLabel.
type selBracket struct {
	widget.BaseWidget
	textSelection
	b *bracketLabel
}

func newSelBracket(b *bracketLabel, copied func(string)) *selBracket {
	s := &selBracket{b: b}
	s.ExtendBaseWidget(s)
	s.self = s
	s.getText = func() string { return b.text }
	s.offsetAt = s.offset
	s.repaint = s.Refresh
	s.copied = copied
	return s
}

// SetText changes the label; the selection goes.
func (s *selBracket) SetText(t string) {
	if t == s.b.text {
		return
	}
	s.anchor, s.caret = 0, 0
	s.b.SetText(t)
	s.Refresh()
}

// width is the label's width up to rune k.
func (s *selBracket) width(k int) float32 {
	r := []rune(s.b.text)
	return fyne.MeasureText(string(r[:min(k, len(r))]), bracketTextSize(s.Theme()), fyne.TextStyle{Bold: true}).Width
}

// offset maps a point to the nearest rune offset of the label.
func (s *selBracket) offset(p fyne.Position) int {
	n := len([]rune(s.b.text))
	prev := float32(0)
	for i := range n {
		w := s.width(i + 1)
		if p.X < (prev+w)/2 {
			return i
		}
		prev = w
	}
	return n
}

// CreateRenderer implements fyne.Widget.
func (s *selBracket) CreateRenderer() fyne.WidgetRenderer {
	return &selBracketRenderer{s: s, hl: canvas.NewRectangle(color.Transparent)}
}

type selBracketRenderer struct {
	s  *selBracket
	hl *canvas.Rectangle
}

func (r *selBracketRenderer) MinSize() fyne.Size { return r.s.b.MinSize() }

func (r *selBracketRenderer) Layout(size fyne.Size) {
	s := r.s
	s.b.Move(fyne.Position{})
	s.b.Resize(size)
	lo, hi := s.bounds()
	if lo == hi {
		r.hl.Hide()
		return
	}
	th := s.Theme()
	x1, x2 := s.width(lo), s.width(hi)
	r.hl.FillColor = themeColor(th, theme.ColorNameSelection)
	r.hl.Move(fyne.NewPos(x1, 0))
	r.hl.Resize(fyne.NewSize(x2-x1, fyne.MeasureText("Mg", bracketTextSize(th), fyne.TextStyle{Bold: true}).Height))
	r.hl.Show()
}

func (r *selBracketRenderer) Refresh() {
	r.Layout(r.s.Size())
	r.hl.Refresh()
	r.s.b.Refresh()
}

func (r *selBracketRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.hl, r.s.b} }

func (r *selBracketRenderer) Destroy() {}
