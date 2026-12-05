package commands_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/cogpit/internal/engine"
	"github.com/guided-traffic/cogpit/internal/engine/commands"
	"github.com/guided-traffic/cogpit/internal/helm"
	"github.com/guided-traffic/cogpit/internal/model"
)

// Delete on a selection of Helm releases is their own uninstall of a selection: one confirmation
// names every release, the namespace and the context; declined, nothing runs; a failure names the
// releases not uninstalled and leaves them in the journal; then each release is uninstalled as Delete
// of one does, and the uninstalled ones leave the selection.
func TestHelmUninstallMany(t *testing.T) {
	journal := engine.NewMemoryHelmJournal()
	h := newHelmHarness(t, journal, nil)
	reg := h.s.Registry()
	apiRef := model.ObjectRef{Context: "test", Kind: helm.ReleaseKind, Namespace: "apps", Name: "api"}
	refs := []model.ObjectRef{webRef, apiRef}
	params := map[string]any{"refs": refs}

	var deletes []string
	for _, c := range reg.SelectionActions([]string{helm.ReleaseKind}) {
		if c.Order == engine.OrderDelete && c.Applicable(h.s, mustJSON(t, params)) {
			deletes = append(deletes, c.ID)
		}
	}
	if !slices.Equal(deletes, []string{"helm.release.uninstallMany"}) {
		t.Errorf("the deletes that apply to a selection of releases: %v, want only helm.release.uninstallMany", deletes)
	}
	if c, _ := reg.Get("helm.release.uninstallMany"); c.Applicable(h.s, mustJSON(t, map[string]any{
		"refs": []model.ObjectRef{{Context: "test", Kind: "secrets", Namespace: "apps", Name: "sh.helm.release.v1.web.v3"}},
	})) {
		t.Error("helm.release.uninstallMany applies to a Secret")
	}

	h.s.UpdateUI(func(u *engine.UIState) { u.Selected = append([]model.ObjectRef(nil), refs...) })

	h.mu.Lock()
	h.answer = false
	h.mu.Unlock()
	if _, err := h.dispatch(engine.OriginGUI, "helm.release.uninstallMany", params); !errors.Is(err, engine.ErrDeclined) {
		t.Fatalf("declined: %v", err)
	}
	asked := h.confirmations()
	if len(asked) != 1 {
		t.Fatalf("%d confirmations, want 1", len(asked))
	}
	req := asked[0]
	if req.Label != "Delete" || req.Danger != engine.DangerDestructive || req.Context != "test" ||
		!slices.Equal(req.Namespaces, []string{"apps"}) || len(req.Objects) != 2 ||
		req.Objects[0].Name != "web" || req.Objects[1].Name != "api" {
		t.Errorf("confirmation %+v", req)
	}
	if got := h.server.recorded(); len(got) != 0 {
		t.Fatalf("declined, yet the server saw %v", got)
	}

	h.mu.Lock()
	h.answer = true
	h.mu.Unlock()
	h.server.mu.Lock()
	h.server.failErr = errors.New("cannot delete \"web\" with kind Deployment: the server rejected it")
	h.server.mu.Unlock()
	_, err := h.dispatch(engine.OriginGUI, "helm.release.uninstallMany", params)
	var many *commands.HelmUninstallManyError
	if !errors.As(err, &many) || len(many.Failed) != 2 || !strings.Contains(err.Error(), "0 of 2 releases uninstalled") ||
		!strings.Contains(err.Error(), "helmreleases/apps/web") || !strings.Contains(err.Error(), "may be left pending") {
		t.Fatalf("failed uninstalls: %v", err)
	}
	if list, _ := journal.List(); len(list) != 2 || list[0].State != engine.HelmOpFailed || list[1].State != engine.HelmOpFailed {
		t.Fatalf("journal after the failures: %+v", list)
	}

	h.server.mu.Lock()
	h.server.failErr = nil
	h.server.mu.Unlock()
	res, err := h.dispatch(engine.OriginGUI, "helm.release.uninstallMany", params)
	if err != nil {
		t.Fatal(err)
	}
	if r := res.(commands.HelmUninstallManyResult); len(r.Uninstalled) != 2 {
		t.Errorf("result %+v", r)
	}
	h.waitRelease(t, "apps", "web", 0)
	h.waitRelease(t, "apps", "api", 0)
	if list, _ := journal.List(); len(list) != 0 {
		t.Errorf("journal after the uninstalls: %+v", list)
	}
	want := []string{"uninstall apps/web", "uninstall apps/api", "uninstall apps/web", "uninstall apps/api"}
	if got := h.server.recorded(); !slices.Equal(got, want) {
		t.Errorf("calls %v, want %v", got, want)
	}
	if sel := h.s.UIState().Selected; len(sel) != 0 {
		t.Errorf("the uninstalled releases stayed selected: %v", sel)
	}
	toasts := h.eventsOf(engine.EventToast)
	if len(toasts) == 0 || toasts[len(toasts)-1].Message != "2 releases uninstalled" {
		t.Errorf("toasts %+v", toasts)
	}
}
