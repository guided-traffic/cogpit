package fyneui

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/guided-traffic/cogpit/internal/engine"
	"github.com/guided-traffic/cogpit/internal/helm"
	"github.com/guided-traffic/cogpit/internal/model"
)

// uninstallManyID is the Helm releases' Delete of a selection (engine/commands/helmuninstallmany.go).
const uninstallManyID = "helm.release.uninstallMany"

// withUninstallMany registers the releases' Delete of a selection in the fake as the engine has it,
// and answers it as the engine does: one confirmation naming every release, its namespace, the
// context and what an uninstall deletes, then nothing more (the fake uninstalls nothing).
func withUninstallMany(t testing.TB, f *fakeEngine) {
	t.Helper()
	err := engine.Register(f.reg, engine.Spec[selectionRefs]{
		ID: uninstallManyID, Label: "Delete", Kinds: []string{helm.ReleaseKind}, Order: engine.OrderDelete, Danger: engine.DangerDestructive,
		Targets: func(_ *engine.Session, p selectionRefs) ([]model.ObjectRef, error) { return p.Refs, nil },
		Run:     func(context.Context, *engine.Session, selectionRefs) (any, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	f.handlers[uninstallManyID] = func(ctx context.Context, inv engine.Invocation) (any, error) {
		var p selectionRefs
		if err := json.Unmarshal(inv.Params, &p); err != nil {
			return nil, err
		}
		f.mu.Lock()
		c, uiCtx := f.confirmer, f.ui.Context
		f.mu.Unlock()
		req := engine.ConfirmRequest{
			Command: inv.ID, Label: "Delete", Danger: engine.DangerDestructive, Origin: inv.Origin, Context: uiCtx, Objects: p.Refs,
			Effects: []engine.Effect{{Name: "Deletes", Value: "every object of each release, its history", Tone: engine.EffectLost}},
		}
		for _, r := range p.Refs {
			req.Kinds = append(req.Kinds, "Release")
			if !slices.Contains(req.Namespaces, r.Namespace) {
				req.Namespaces = append(req.Namespaces, r.Namespace)
			}
		}
		ok, err := c.Confirm(ctx, req)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrDeclined
		}
		return nil, nil
	}
}

// releasesSelected opens the Releases view with two releases checked and no drawer.
func releasesSelected(t *testing.T, mode ThemeMode) (*shell, fyne.Window, *mainQueue, *fakeEngine) {
	t.Helper()
	f, _ := releasesFake(t)
	withDeleteMany(t, f)
	withUninstallMany(t, f)
	f.ui.Selected, f.ui.Drawer = nil, nil
	sh, w, q := newTestShell(t, f, Options{Theme: mode})
	q.until(t, "the releases", func() bool { return len(sh.kinds) > 0 && sh.view.snap != nil && len(sh.view.snap.Rows) == 6 })
	rows := sh.view.snap.Rows
	f.update(func(u *engine.UIState) { u.Selected = []model.ObjectRef{rows[0].Ref, rows[2].Ref} })
	q.until(t, "two releases selected", func() bool { return len(sh.ui.Selected) == 2 && sh.view.check.bar.root.Visible() })
	return sh, w, q, f
}

// The selection bar of the Helm Releases view offers Delete, which runs the releases' own
// uninstall of a selection with one confirmation naming them; never the cluster's delete, which
// releases are not objects of.
func TestReleasesSelectionBarUninstalls(t *testing.T) {
	sh, w, q, f := releasesSelected(t, ThemeDark)
	bar := sh.view.check.bar
	q.until(t, "Delete", func() bool { return bar.delID == uninstallManyID })
	settle(w)
	if !bar.plate.Visible() || bar.del.Disabled() || bar.del.tip != deleteSelectedTip {
		t.Fatalf("the bar's Delete on releases: shown %v, disabled %v, tip %q", bar.plate.Visible(), bar.del.Disabled(), bar.del.tip)
	}

	test.Tap(bar.del)
	q.until(t, "the confirmation", func() bool { return sh.confirmer.current != nil })
	calls := f.callsOf(uninstallManyID)
	if len(calls) != 1 {
		t.Fatalf("%d uninstalls of a selection, want 1", len(calls))
	}
	got := decodeParams[selectionRefs](t, calls[0]).Refs
	if len(got) != 2 || got[0].Kind != helm.ReleaseKind || !slices.EqualFunc(got, sh.ui.Selected, model.ObjectRef.Same) {
		t.Errorf("uninstallMany got %v, the selection is %v", got, sh.ui.Selected)
	}
	test.Tap(sh.confirmer.current.cancel)
	q.until(t, "the confirmation closed", func() bool { return sh.confirmer.current == nil })
	if n := len(f.callsOf("object.deleteMany")); n != 0 {
		t.Errorf("the cluster's delete ran %d times on releases", n)
	}
}

// renderReleasesSelection shows the Releases view with two releases checked and the bar's Delete
// under the pointer, its tooltip shown.
func renderReleasesSelection(t *testing.T, mode ThemeMode, name string) {
	sh, w, q, _ := releasesSelected(t, mode)
	bar := sh.view.check.bar
	q.until(t, "Delete", func() bool { return bar.delID == uninstallManyID && bar.plate.Visible() })
	settle(w)
	sh.tip.delay = time.Millisecond
	test.MoveMouse(w.Canvas(), middleOf(bar.del))
	q.until(t, "the tooltip", func() bool { return sh.tip.visibleText() == bar.del.tip })
	savePNG(t, w, name)
}

// renderReleasesUninstallConfirm shows the confirmation the bar's Delete asks on two releases.
func renderReleasesUninstallConfirm(t *testing.T, mode ThemeMode, name string) {
	sh, w, q, _ := releasesSelected(t, mode)
	bar := sh.view.check.bar
	q.until(t, "Delete", func() bool { return bar.delID == uninstallManyID })
	settle(w)
	test.Tap(bar.del)
	q.until(t, "the confirmation", func() bool { return sh.confirmer.current != nil })
	settle(w)
	savePNG(t, w, name)
	test.Tap(sh.confirmer.current.cancel)
}

func TestRenderReleasesSelectionDark(t *testing.T) {
	renderReleasesSelection(t, ThemeDark, "helm_releases_selection_dark.png")
	renderReleasesUninstallConfirm(t, ThemeDark, "helm_releases_uninstall_confirm_dark.png")
}
