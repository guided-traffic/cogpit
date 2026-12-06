package fyneui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
)

// A toast never grows past the window: its text sits in a scroller, and the toasts' layout caps
// each card at toastShare of the window's height above the status bar (D-99). A short message
// shows whole; a long one (a selection's delete refused for every pod) scrolls with the wheel and
// stays selectable inside the scroller (a drag, a double click, ⌘C), the copy icon copying the
// whole message.

// toastShare is the part of the window's height above the status bar one toast may take: the
// top bar and the view's head stay in sight.
const toastShare = 2.0 / 3

// toastMinLines is how many lines of its text a toast shows, however small the window.
const toastMinLines = 3

// toastTextLayout lays out a toast's text scroller: as high as the text, at most max. The
// scroller's own minimum (a few lines' worth) does not count, so a one-line toast stays one line high.
type toastTextLayout struct {
	text *selParagraph
	max  float32 // 0: no cap yet
}

func (l *toastTextLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	s := l.text.MinSize()
	if l.max > 0 && s.Height > l.max {
		s.Height = l.max
	}
	return s
}

func (l *toastTextLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		o.Move(fyne.Position{})
		o.Resize(size)
	}
}

// newToastScroll puts a toast's text in a scroller whose height fit caps.
func (c *toastCard) newToastScroll(text *selParagraph) fyne.CanvasObject {
	c.textLayout = &toastTextLayout{text: text}
	c.scroll = newVScroll(text)
	c.textBox = container.New(c.textLayout, c.scroll)
	return c.textBox
}

// fit caps the card at height h: its text gets what the title, the icons and the padding leave,
// and never fewer than toastMinLines lines. It reports whether the cap changed.
func (c *toastCard) fit(h float32) bool {
	if c.textLayout == nil {
		return false
	}
	_, lineH := c.text.metrics()
	chrome := c.content.MinSize().Height - c.textBox.MinSize().Height
	room := fyne.Max(h-chrome, toastMinLines*lineH)
	if room == c.textLayout.max {
		return false
	}
	c.textLayout.max = room
	return true
}
