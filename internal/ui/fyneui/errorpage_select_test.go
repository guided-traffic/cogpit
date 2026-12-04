package fyneui

import (
	"testing"

	"fyne.io/fyne/v2"
)

// Every text on the error page is selectable: no line, paragraph or bracket head stands outside a
// selectable wrapper. A drag across the cause selects it, ⌘C copies it; a double click picks a word
// in the centred tagline and in the head.
func TestErrorPageTextsSelectable(t *testing.T) {
	sh, w, q, f, _ := marksScene(t, ThemeDark, false)
	failRestored(f, cFailed)
	p := sh.tabs.errPage
	q.until(t, "the error page", func() bool { return p.shown && len(p.rows) == 5 })
	settle(w)

	wrapped := map[fyne.CanvasObject]bool{}
	for _, s := range findAll[*selLine](p.root) {
		wrapped[s.line] = true
	}
	var tagline *selParagraph
	for _, s := range findAll[*selParagraph](p.root) {
		wrapped[s.p] = true
		if s.p.center {
			tagline = s
		}
	}
	for _, s := range findAll[*selBracket](p.root) {
		wrapped[s.b] = true
	}
	for _, l := range findAll[*textLine](p.root) {
		if !wrapped[l] {
			t.Errorf("the line %q is not selectable", l.text)
		}
	}
	for _, para := range findAll[*paragraph](p.root) {
		if !wrapped[para] {
			t.Errorf("the paragraph %q is not selectable", para.text)
		}
	}
	for _, b := range findAll[*bracketLabel](p.root) {
		if !wrapped[b] {
			t.Errorf("the head %q is not selectable", b.text)
		}
	}

	cause := p.causeS
	_, lineH := cause.metrics()
	from, to := fyne.NewPos(0, lineH/2), fyne.NewPos(cause.Size().Width, cause.Size().Height-1)
	pressAt(cause, from)
	dragTo(cause, from, to)
	cause.DragEnd()
	if got := cause.SelectedText(); got != p.cause.text {
		t.Errorf("the drag selected %q, want %q", got, p.cause.text)
	}
	cause.TypedShortcut(&fyne.ShortcutCopy{})
	if got := sh.app.Clipboard().Content(); got != p.cause.text {
		t.Errorf("⌘C copied %q", got)
	}

	if tagline == nil {
		t.Fatal("no centred tagline")
	}
	size, lh := tagline.metrics()
	first := tagline.lines[0]
	x := tagline.shift(first) + fyne.MeasureText("This is an e", size, tagline.p.style).Width
	if tagline.shift(first) <= 0 {
		t.Errorf("the tagline's first line %q is not centred in %.0f", first.text, tagline.Size().Width)
	}
	tagline.DoubleTapped(&fyne.PointEvent{Position: fyne.NewPos(x, lh/2)})
	if got := tagline.SelectedText(); got != "error" {
		t.Errorf("a double click on the tagline's \"error\" selected %q", got)
	}

	head := p.headS
	head.DoubleTapped(&fyne.PointEvent{Position: fyne.NewPos(head.width(2), 2)})
	if got := head.SelectedText(); got != "error" {
		t.Errorf("a double click on the head selected %q", got)
	}
}
