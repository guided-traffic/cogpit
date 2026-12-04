package fyneui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/guided-traffic/cogpit/internal/engine"
)

// TestSearchToggles: "Aa" and ".*" sit inside the search field, each click sends ui.setFilter with
// the field's text and the flipped switch (a pending debounced send dropped), the switches follow
// the engine's state whoever set it, and a pattern that does not compile shows the error border, a
// red ".*" and the reason in its tooltip.
func TestSearchToggles(t *testing.T) {
	f := connectedFake(t, 20)
	sh, _, q := newTestShell(t, f, Options{})
	q.until(t, "kinds", func() bool { return len(sh.kinds) > 0 })
	tg := sh.view.toggles
	if sh.view.search.ActionItem == nil || len(findAll[*tipButton](sh.view.search.ActionItem)) != 3 || tg.clear.Visible() ||
		tg.matchCase.Text != "Aa" || tg.regex.Text != ".*" || tg.matchCase.tip != tipMatchCase || tg.regex.tip != tipRegex {
		t.Fatal("the search field has no Aa and .* switches")
	}
	if tg.matchCase.Importance != widget.LowImportance || tg.regex.Importance != widget.LowImportance || tg.ring.Visible() {
		t.Fatal("the switches start on, or the field in error")
	}

	// Typing, then a click before the debounce fires: one call with the text and the switch.
	sh.searchWait = time.Hour // the click comes before the pause ends, however slow the runner
	test.Type(sh.view.search, "web")
	test.Tap(tg.matchCase)
	if fireTimer(sh.view.searchTimer) {
		t.Error("the typed text is still pending after the click sent it with the switch")
	}
	q.until(t, "ui.setFilter", func() bool { return len(f.callsOf("ui.setFilter")) == 1 })
	p := decodeParams[filterParams](t, f.callsOf("ui.setFilter")[0])
	if p.Filter != "web" || p.MatchCase == nil || !*p.MatchCase || p.Regex != nil {
		t.Fatalf("Aa sent %+v", p)
	}
	q.until(t, "Aa on", func() bool { return tg.matchCase.Importance == widget.HighImportance && sh.view.filterBusy == 0 })
	if n := len(f.callsOf("ui.setFilter")); n != 1 {
		t.Fatalf("%d ui.setFilter calls: the debounced text was sent besides the switch", n)
	}

	test.Tap(tg.regex)
	q.until(t, "the second call", func() bool { return len(f.callsOf("ui.setFilter")) == 2 })
	if p := decodeParams[filterParams](t, f.callsOf("ui.setFilter")[1]); p.Regex == nil || !*p.Regex || p.MatchCase != nil {
		t.Fatalf(".* sent %+v", p)
	}
	q.until(t, ".* on", func() bool { return tg.regex.Importance == widget.HighImportance && f.UIState().FilterOptions.Regex })

	// A pattern half typed: the error shows at once, before the engine has the text.
	test.Type(sh.view.search, "(")
	if !tg.ring.Visible() || tg.regex.Importance != widget.DangerImportance || !strings.Contains(tg.regex.tip, "missing closing )") {
		t.Fatalf("invalid pattern: ring %v, .* %v, tip %q", tg.ring.Visible(), tg.regex.Importance, tg.regex.tip)
	}
	test.Type(sh.view.search, ")")
	if tg.ring.Visible() || tg.regex.Importance != widget.HighImportance || tg.regex.tip != tipRegex {
		t.Fatalf("valid again: ring %v, .* %v, tip %q", tg.ring.Visible(), tg.regex.Importance, tg.regex.tip)
	}
	if !fireTimer(sh.view.searchTimer) {
		t.Fatal("no pause pending after the typing")
	}
	q.until(t, "the text sent", func() bool { return f.UIState().Filter == "web()" })

	// An agent switches regex off: the switches and the field follow.
	go f.update(func(u *engine.UIState) {
		u.Filter, u.FilterOptions = "web(", engine.FilterOptions{MatchCase: true}
	})
	q.until(t, ".* off", func() bool { return tg.regex.Importance == widget.LowImportance && sh.view.search.Text == "web(" })
	if tg.ring.Visible() || tg.matchCase.Importance != widget.HighImportance {
		t.Errorf("without regex %q is terms: ring %v, Aa %v", sh.view.search.Text, tg.ring.Visible(), tg.matchCase.Importance)
	}
}

// renderSearchToggles renders the Pods view with both switches on and a pattern that does not
// compile: "Aa" in the accent colour, ".*" red, the field's border red.
func renderSearchToggles(t *testing.T, mode ThemeMode, name string) {
	f := connectedFake(t, 20)
	f.ui.Filter, f.ui.FilterOptions = "^web-(", engine.FilterOptions{MatchCase: true, Regex: true}
	sh, w, q := newTestShell(t, f, Options{Theme: mode})
	q.until(t, "the view", func() bool {
		return len(sh.kinds) > 0 && sh.view.snap != nil && sh.diag.total > 0 && sh.view.search.Text == "^web-("
	})
	if !sh.view.toggles.ring.Visible() {
		t.Fatal("no error border")
	}
	settle(w)
	savePNG(t, w, name)
}

func TestRenderSearchTogglesDark(t *testing.T) {
	renderSearchToggles(t, ThemeDark, "search_toggles_dark.png")
}

// TestSearchClearButton: the clear button shows while the field holds text; a click empties the
// field, sends the empty search, keeps the switches and leaves the keyboard in the field.
func TestSearchClearButton(t *testing.T) {
	f := connectedFake(t, 20)
	sh, w, q := newTestShell(t, f, Options{})
	q.until(t, "kinds", func() bool { return len(sh.kinds) > 0 })
	tg := sh.view.toggles
	sh.searchWait = time.Millisecond
	test.Type(sh.view.search, "web")
	q.until(t, "the search sent", func() bool { return f.UIState().Filter == "web" && sh.view.filterBusy == 0 })
	if !tg.clear.Visible() || tg.clear.tip != tipClear {
		t.Fatalf("with text in the field the clear button shows %v, tip %q", tg.clear.Visible(), tg.clear.tip)
	}
	test.Tap(tg.matchCase)
	q.until(t, "Aa on", func() bool { return f.UIState().FilterOptions.MatchCase && sh.view.filterBusy == 0 })

	test.Tap(tg.clear)
	if sh.view.search.Text != "" || tg.clear.Visible() {
		t.Errorf("after the click: text %q, clear button shown %v", sh.view.search.Text, tg.clear.Visible())
	}
	q.until(t, "the empty search sent", func() bool { return f.UIState().Filter == "" && sh.view.filterBusy == 0 })
	if !f.UIState().FilterOptions.MatchCase {
		t.Error("clearing the search turned Aa off")
	}
	if w.Canvas().Focused() != sh.view.search {
		t.Errorf("the keyboard went to %T", w.Canvas().Focused())
	}
}

// TestSearchFieldsHaveNoScrollBar: a search field's scroll bars have no size, so a text or a
// placeholder wider than the field never shows one.
func TestSearchFieldsHaveNoScrollBar(t *testing.T) {
	f := connectedFake(t, 20)
	sh, w, q := newTestShell(t, f, Options{})
	q.until(t, "kinds", func() bool { return len(sh.kinds) > 0 })
	sh.view.search.SetPlaceHolder("Search " + strings.Repeat("kustomizations ", 10) + "…")
	settle(w)
	for _, o := range []interface{ Theme() fyne.Theme }{sh.view.search, sh.side.head.entry} {
		th := o.Theme()
		if a, b := th.Size(theme.SizeNameScrollBar), th.Size(theme.SizeNameScrollBarSmall); a != 0 || b != 0 {
			t.Errorf("%T: scroll bar sizes %.0f and %.0f, want none", o, a, b)
		}
	}
	// The entry's own scroller and its bars, made when the field is drawn, have the sizes too.
	scrollers := 0
	for _, o := range findAll[fyne.Widget](sh.view.search) {
		kind := fmt.Sprintf("%T", o) // *widget.Scroll, *widget.scrollBarArea, *widget.scrollBar
		if !strings.HasPrefix(kind, "*widget.Scroll") && !strings.HasPrefix(kind, "*widget.scrollBar") {
			continue
		}
		scrollers++
		if th := theme.CurrentForWidget(o); th.Size(theme.SizeNameScrollBar) != 0 {
			t.Errorf("%s in the search field has a bar of %.0f", kind, th.Size(theme.SizeNameScrollBar))
		}
	}
	if scrollers == 0 {
		t.Error("no scroller in the search field")
	}
}
