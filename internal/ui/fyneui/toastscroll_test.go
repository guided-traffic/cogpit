package fyneui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// refusedDeletes is the error of a selection's delete the cluster refused for every pod: far
// longer than a window is high in a toast's width.
func refusedDeletes(n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "deleted 0 of %d objects; not deleted: ", n)
	for i := range n {
		if i > 0 {
			b.WriteString("; ")
		}
		name := fmt.Sprintf("external-haproxy-ingress-controller-6558dd4dcd-%05d", i)
		fmt.Fprintf(&b, "pods/external-ingress/%s: delete pods external-ingress/%s: pods %q is forbidden: "+
			"User \"dex:jdoe\" cannot delete resource \"pods\" in API group \"\" in the namespace \"external-ingress\"", name, name, name)
	}
	b.WriteString(". Nothing was retried.")
	return b.String()
}

// toastRoom is the height a toast may take in a window of height h.
func toastRoom(h float32) float32 {
	th := fyne.CurrentApp().Settings().Theme()
	pad := th.Size(theme.SizeNamePadding) * 3
	return (h - th.Size(sizeStatusHeight) - 2*pad) * toastShare
}

// TestToastLongMessageScrolls: a message longer than the window fits a toast capped at its share of
// the window; its text scrolls with the wheel, a drag selects in the scrolled part, and the whole
// text, the part out of sight included, selects and copies. A smaller window makes the toast smaller.
func TestToastLongMessageScrolls(t *testing.T) {
	sh, w, _ := newTestShell(t, connectedFake(t, 3), Options{Theme: ThemeDark})
	sh.toastTime = time.Hour
	msg := refusedDeletes(12)
	sh.toast("error", msg)
	settle(w)
	card := toastCards(sh)[0]
	room := toastRoom(w.Canvas().Size().Height)
	if h := card.Size().Height; h > room+0.5 || h < room/2 {
		t.Errorf("the toast is %v high, want at most %v and near it", h, room)
	}
	text, scroll := card.text, card.scroll
	if text.Size().Height <= scroll.Size().Height {
		t.Fatalf("the text (%v) fits its scroller (%v): nothing to scroll", text.Size().Height, scroll.Size().Height)
	}
	if card.Position().Y < 0 {
		t.Errorf("the toast starts above the window, at %v", card.Position().Y)
	}

	_, lineH := text.metrics()
	scroll.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, -10*lineH)})
	off := scroll.Offset.Y
	if off <= 0 {
		t.Fatal("the wheel did not scroll the toast's text")
	}
	line := int((off + lineH/2) / lineH) // the first line in sight
	from, to := fyne.NewPos(1, off+lineH/2), fyne.NewPos(text.Size().Width, off+lineH*1.5)
	pressAt(text, from)
	dragTo(text, from, to)
	text.DragEnd()
	if sel := text.SelectedText(); !strings.HasPrefix(sel, text.lines[line].text) || !strings.Contains(sel, text.lines[line+1].text) {
		t.Errorf("a drag over the scrolled lines %d and %d selected %q", line, line+1, sel)
	}
	text.TypedShortcut(&fyne.ShortcutSelectAll{})
	text.TypedShortcut(&fyne.ShortcutCopy{})
	if got := sh.app.Clipboard().Content(); got != msg {
		t.Errorf("select all and copy took %d of the message's %d characters", len(got), len(msg))
	}

	w.Resize(fyne.NewSize(1000, 500))
	settle(w)
	small := toastRoom(w.Canvas().Size().Height)
	if h := card.Size().Height; h > small+0.5 {
		t.Errorf("in a smaller window the toast is %v high, want at most %v", h, small)
	}
}

// TestToastShortMessageUncapped: a short message's toast is as high as its text, the scroller
// adding nothing.
func TestToastShortMessageUncapped(t *testing.T) {
	sh, w, _ := newTestShell(t, connectedFake(t, 3), Options{Theme: ThemeDark})
	sh.toastTime = time.Hour
	sh.toast("info", "Copied")
	settle(w)
	card := toastCards(sh)[0]
	if got, want := card.scroll.Size().Height, card.text.MinSize().Height; got != want {
		t.Errorf("a one-line toast's text box is %v high, its text %v", got, want)
	}
}

// TestRenderToastLong: a long error in a window of ordinary height (a look only: COGPIT_PNG_DIR).
func TestRenderToastLong(t *testing.T) {
	sh, w, _, _ := podDrawerScene(t, ThemeDark)
	w.Resize(fyne.NewSize(1200, 760))
	sh.toastTime = time.Hour
	sh.toast("error", refusedDeletes(12))
	awaitScene(t, w)
	settle(w)
	lookPNG(t, w, "toast_long_dark.png")
}
