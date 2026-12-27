package fyneui

import (
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"

	"github.com/guided-traffic/cogpit/internal/engine"
	"github.com/guided-traffic/cogpit/internal/model"
)

// deleteDetail makes the engine answer for the drawer's object as for one the cluster no longer
// has, and returns the detail it had.
func deleteDetail(t *testing.T, sh *shell, f *fakeEngine, q *mainQueue) *engine.DetailModel {
	t.Helper()
	ref := *sh.ui.Drawer
	f.mu.Lock()
	was := f.details[ref.String()]
	f.details[ref.String()] = &engine.DetailModel{Ref: ref, Title: was.Title, Missing: true, NoEvents: was.NoEvents, Plain: was.Plain}
	f.mu.Unlock()
	go f.emit(engine.Event{Type: engine.EventDetail})
	q.until(t, "the drawer of a deleted object", sh.drawer.gone)
	return was
}

// setDetail makes the engine answer with m again.
func setDetail(f *fakeEngine, m *engine.DetailModel) {
	f.mu.Lock()
	f.details[m.Ref.String()] = m
	f.mu.Unlock()
	go f.emit(engine.Event{Type: engine.EventDetail})
}

// forwardCount counts the Forward… buttons beside the ports: those offered, and those greyed with
// the deleted object as the reason.
func forwardCount(sh *shell) (on, off int) {
	on = len(forwardButtons(sh))
	for _, b := range findAll[*tipButton](sh.drawer.details) {
		if b.Text == "Forward…" && b.Disabled() && strings.Contains(b.tip, goneReason) {
			off++
		}
	}
	return on, off
}

// TestDrawerKeepsADeletedObject: a pod deleted while its drawer is open keeps its last details,
// events, YAML and scroll position, says that it is gone and since when, and greys every action
// but the name's copy; a pod of the same name that comes back takes the drawer over.
func TestDrawerKeepsADeletedObject(t *testing.T) {
	f := kindsFake(t, "pods")
	registerProbes(t, f)
	p := richPod(t)
	ref := model.ObjectRef{Context: "demo", Kind: "pods", Namespace: p.ns, Name: p.name}
	f.ui.Selected, f.ui.Drawer = []model.ObjectRef{ref}, &ref
	sh, w, q := newTestShell(t, f, Options{})
	d := sh.drawer
	q.until(t, "the drawer with its metrics' answer", func() bool {
		return d.last != nil && len(d.details.Objects) > 2 && len(d.actions.Objects) > 0 && !slices.Contains(drawerTexts(sh), "Loading metrics…")
	})
	settle(w)
	texts, yaml, status := drawerTexts(sh), d.yaml.Text(), d.status.text
	icons := len(d.actions.Objects)
	if on, _ := forwardCount(sh); yaml == "" || on == 0 {
		t.Fatal("the fixture pod has no YAML or no port to forward")
	}
	d.scroll.ScrollToOffset(fyne.NewPos(0, 120))
	at := d.scroll.Offset

	was := deleteDetail(t, sh, f, q)
	settle(w)
	if want := "Deleted from the cluster · last seen " + sh.timeFormat().FormatTime(fixedNow); !d.missingSel.Visible() || d.missing.text != want {
		t.Errorf("the line under the title: shown %v, %q, want %q", d.missingSel.Visible(), d.missing.text, want)
	}
	// A port was a link that forwards it: now it is plain text, the one text more.
	got := slices.DeleteFunc(drawerTexts(sh), func(s string) bool { return s == "http: 8080/TCP" })
	if strings.Join(got, "|") != strings.Join(texts, "|") {
		t.Errorf("the details changed:\n%q\n%q", got, texts)
	}
	if d.yaml.Text() != yaml || d.status.text != status || d.scroll.Offset != at {
		t.Errorf("YAML kept %v, status %q, scrolled to %v, want %v", d.yaml.Text() == yaml, d.status.text, d.scroll.Offset, at)
	}
	if len(d.actions.Objects) != icons {
		t.Errorf("%d action icons, want %d", len(d.actions.Objects), icons)
	}
	for _, o := range d.actions.Objects {
		if b := o.(*tipButton); !b.Disabled() || !strings.Contains(b.tip, goneReason) {
			t.Errorf("the action %q is offered on a deleted pod", b.tip)
		}
	}
	if on, off := forwardCount(sh); on != 0 || off == 0 {
		t.Errorf("Forward… on a deleted pod: %d offered, %d greyed", on, off)
	}

	// The next events of the cache change nothing: the time stays when it was found gone.
	details := d.details.Objects[0]
	d.request()
	q.until(t, "the next answer", func() bool { return !d.busy })
	if !d.gone() || d.details.Objects[0] != details {
		t.Error("the kept details were built again")
	}

	setDetail(f, was)
	q.until(t, "the pod again", func() bool { return !d.gone() })
	settle(w)
	if on, off := forwardCount(sh); d.missingSel.Visible() || on == 0 || off != 0 {
		t.Errorf("a pod of the same name: the line shown %v, Forward… %d offered, %d greyed", d.missingSel.Visible(), on, off)
	}
	if b := d.actions.Objects[0].(*tipButton); strings.Contains(b.tip, goneReason) {
		t.Errorf("the action %q is still greyed", b.tip)
	}
}

// TestGoneActionsKeepTheNamesCopy: the name of a deleted object can still be copied.
func TestGoneActionsKeepTheNamesCopy(t *testing.T) {
	acts := []actionState{{cmd: &engine.Command{ID: copyNameID}}, {cmd: &engine.Command{ID: "pod.logs"}}}
	got := goneActions(acts)
	if got[0].reason != "" || got[1].reason != goneReason || acts[1].reason != "" {
		t.Errorf("reasons %q, %q; the input's %q", got[0].reason, got[1].reason, acts[1].reason)
	}
}

// TestGoneText: only what the cluster held was deleted from it.
func TestGoneText(t *testing.T) {
	for _, c := range []struct {
		m    engine.DetailModel
		want string
	}{
		{engine.DetailModel{Ref: model.ObjectRef{Kind: "pods"}}, "Deleted from the cluster"},
		{engine.DetailModel{Ref: model.ObjectRef{Kind: "helmreleases"}, NoEvents: true, Plain: true}, "Deleted from the cluster"},
		{engine.DetailModel{Ref: model.ObjectRef{Kind: kindPortForwards}, NoEvents: true}, "No longer there"},
	} {
		if got := goneText(&c.m); got != c.want {
			t.Errorf("%s: %q, want %q", c.m.Ref.Kind, got, c.want)
		}
	}
}

// TestDrawerOfAnObjectNeverSeen: a link to an object that is long gone has no last details.
func TestDrawerOfAnObjectNeverSeen(t *testing.T) {
	f := kindsFake(t, "pods")
	ref := model.ObjectRef{Context: "demo", Kind: "pods", Namespace: "shop", Name: "long-gone"}
	f.details[ref.String()] = &engine.DetailModel{Ref: ref, Title: "Pod: long-gone", Missing: true}
	f.ui.Drawer = &ref
	sh, _, q := newTestShell(t, f, Options{})
	d := sh.drawer
	q.until(t, "the drawer", func() bool { return d.last != nil })
	if d.gone() || !d.missingSel.Visible() || d.missing.text != missingText {
		t.Errorf("gone %v, the line shown %v, %q", d.gone(), d.missingSel.Visible(), d.missing.text)
	}
}

// TestDeletedConfigMapKeepsTheTypedText: the values and the user's typing stay, read-only.
func TestDeletedConfigMapKeepsTheTypedText(t *testing.T) {
	sh, _, q, f, _ := cmShell(t, ThemeDark)
	cd := cmDataOf(sh)
	r := cd.rows["allow-localhost"]
	typeInto(r, "always")
	reads := len(f.callsOf("configMap.readData"))
	was := deleteDetail(t, sh, f, q)
	if cmDataOf(sh) != cd || r.view.Text() != "always" || !r.view.ReadOnly() || !cd.save.Disabled() {
		t.Errorf("text %q, read-only %v, save disabled %v", r.view.Text(), r.view.ReadOnly(), cd.save.Disabled())
	}
	if cd.status.text != "Read-only: "+goneReason {
		t.Errorf("status %q", cd.status.text)
	}
	if n := len(f.callsOf("configMap.readData")); n != reads {
		t.Errorf("%d reads of a deleted Config Map", n-reads)
	}
	setDetail(f, was)
	q.until(t, "the values editable again", func() bool { return !r.view.ReadOnly() })
	if r.view.Text() != "always" || cd.save.Disabled() {
		t.Errorf("after it came back: text %q, save disabled %v", r.view.Text(), cd.save.Disabled())
	}
}

// TestDeletedSecretMasksItsValues: a shown value leaves the window, a typed one stays, masked.
func TestDeletedSecretMasksItsValues(t *testing.T) {
	sh, w, q, f, _ := secShell(t, ThemeDark)
	showKey(t, sh, q, "DB_HOST")
	r := showKey(t, sh, q, "DB_PASSWORD")
	settle(w)
	typeIntoRow(r.cmRow, secTyped)
	deleteDetail(t, sh, f, q)
	sd := secDataOf(sh)
	if sd.rows["DB_HOST"] != nil {
		t.Error("the shown value is still in the window's memory")
	}
	if got := sd.rows["DB_PASSWORD"]; got != r || !r.masked || r.view.Text() != secTyped || !r.view.ReadOnly() || !sd.save.Disabled() {
		t.Errorf("the typed value: kept %v, masked %v, read-only %v, save disabled %v", got == r, r.masked, r.view.ReadOnly(), sd.save.Disabled())
	}
	if n := len(drawerButtons(sh.drawer)["Hide"]); n != 0 {
		t.Errorf("%d values are shown", n)
	}
	var greyed []string
	for _, b := range findAll[*tipButton](sd.list) {
		if b.Disabled() {
			greyed = append(greyed, b.tip)
		}
	}
	if !slices.Contains(greyed, showLabel+": "+goneReason) || !slices.Contains(greyed, b64Tip+": "+goneReason) {
		t.Errorf("greyed: %q", greyed)
	}
	// A read under way when the Secret went keeps nothing.
	if sd.keepWhole(engine.RevealParams{Key: "DB_USER", ResourceVersion: sd.latest}, engine.SecretValue{Value: "x"}) {
		t.Error("a late answer put a value into the drawer of a deleted Secret")
	}
}

// TestUninstalledReleaseKeepsItsValues: the values stay as last read, read-only.
func TestUninstalledReleaseKeepsItsValues(t *testing.T) {
	sh, _, q, f, _ := releaseDrawerShell(t, ThemeDark)
	rv := sh.drawer.kept[releaseValuesKey].(*releaseValues)
	text := rv.view.Text()
	was := deleteDetail(t, sh, f, q)
	if rv.view.Text() != text || text == "" || !rv.view.ReadOnly() || !rv.save.Disabled() || !rv.userOnly.Disabled() {
		t.Errorf("text kept %v, read-only %v, save disabled %v", rv.view.Text() == text, rv.view.ReadOnly(), rv.save.Disabled())
	}
	if strings.Contains(releaseDrawerText(sh.drawer), "Open revisions") {
		t.Error("the revisions of an uninstalled release are offered")
	}
	setDetail(f, was)
	q.until(t, "the release again", func() bool { return !rv.view.ReadOnly() && !rv.save.Disabled() })
}

// TestRenderDrawerDeletedDark renders the drawer of a pod deleted while it was open.
func TestRenderDrawerDeletedDark(t *testing.T) {
	f := kindsFake(t, "pods")
	registerProbes(t, f)
	p := richPod(t)
	ref := model.ObjectRef{Context: "demo", Kind: "pods", Namespace: p.ns, Name: p.name}
	f.ui.Selected, f.ui.Drawer = []model.ObjectRef{ref}, &ref
	sh, w, q := newTestShell(t, f, Options{Theme: ThemeDark})
	q.until(t, "the drawer", func() bool { return sh.drawer.last != nil && len(sh.drawer.details.Objects) > 2 && len(sh.kinds) > 0 })
	settle(w)
	deleteDetail(t, sh, f, q)
	sh.drawer.scroll.ScrollToOffset(fyne.NewPos(0, 420)) // a port's greyed Forward… in the view
	settle(w)
	savePNG(t, w, "drawer_deleted_dark.png")
}

// TestRenderSecretDeletedDark renders the drawer of a Secret deleted while a value was shown.
func TestRenderSecretDeletedDark(t *testing.T) {
	sh, w, q, f, _ := secShell(t, ThemeDark)
	showKey(t, sh, q, "DB_HOST")
	r := showKey(t, sh, q, "DB_PASSWORD")
	typeIntoRow(r.cmRow, secTyped)
	deleteDetail(t, sh, f, q)
	settle(w)
	savePNG(t, w, "secret_deleted_dark.png")
}
