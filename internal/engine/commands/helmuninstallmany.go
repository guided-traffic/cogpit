package commands

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/cogpit/internal/engine"
	"github.com/guided-traffic/cogpit/internal/helm"
	"github.com/guided-traffic/cogpit/internal/model"
)

// Delete of a selection of Helm releases: the Releases view's selection bar and selection menu
// uninstall the checked releases as Delete of one does (helm.release.uninstall), after one
// confirmation for every origin naming them all, their namespaces and the context; then each in
// turn, bound to the revision the user confirmed. object.deleteMany does not apply to releases,
// which are no objects of the cluster's API.

const uninstallManyID = "helm.release.uninstallMany"

// HelmUninstallManyResult is helm.release.uninstallMany's result: the releases uninstalled.
type HelmUninstallManyResult struct {
	Uninstalled []model.ObjectRef `json:"uninstalled"`
}

// HelmUninstallManyError is helm.release.uninstallMany's error when it did not uninstall every
// release: which it uninstalled and which not, each with its reason. Nothing is retried.
type HelmUninstallManyError struct {
	Uninstalled []model.ObjectRef `json:"uninstalled"`
	Failed      []DeleteFailure   `json:"failed"`
}

func (e *HelmUninstallManyError) Error() string {
	parts := make([]string, 0, len(e.Failed))
	for _, f := range e.Failed {
		parts = append(parts, f.Ref.String()+": "+f.Error)
	}
	return fmt.Sprintf("%d of %d releases uninstalled; not uninstalled: %s", len(e.Uninstalled), len(e.Uninstalled)+len(e.Failed),
		strings.Join(parts, "; "))
}

func registerHelmUninstallMany(g *registrar) {
	add(g, engine.Spec[selectionParams]{
		ID: uninstallManyID, Label: labelDelete, MenuPath: "Helm/Uninstall Selected", Kinds: []string{helm.ReleaseKind},
		Order: engine.OrderDelete, RowKeys: deleteKeys, Danger: engine.DangerDestructive,
		Verbs: releaseSecretVerbs("list", "get", "update", "delete"),
		Description: "Uninstalls several Helm releases at once, as Delete on the Helm Releases view's selection does: one " +
			"confirmation names every release, their namespaces and the context, for every origin; then each is uninstalled " +
			"as helm_release_uninstall does (its hooks run, every object of the release and its history deleted), bound to " +
			"the revision the user confirmed, one after the other. At most 500. When one is not uninstalled the others still " +
			"are; nothing is retried. Uninstalled releases leave the selection. An uninstall a crash of Cogpit interrupts " +
			"stays in helm_pendingOperations. " + jobManyDescription + " Always asks the user to confirm.",
		Enabled: func(s *engine.Session, p selectionParams) error {
			if len(p.Refs) == 0 {
				return errors.New("no releases are selected")
			}
			if len(p.Refs) > engine.MaxSelection {
				return fmt.Errorf("at most %d releases at once, %d are selected", engine.MaxSelection, len(p.Refs))
			}
			for _, r := range p.Refs {
				if _, err := cachedOfKind(s, r, helm.ReleaseKind); err != nil {
					return fmt.Errorf("%s: %w", r.String(), err)
				}
				if err := helmWritable(s, r); err != nil {
					return err
				}
			}
			return nil
		},
		Targets: func(s *engine.Session, p selectionParams) ([]model.ObjectRef, error) {
			return releaseTargets(s, p.Refs)
		},
		Effects: func(*engine.Session, selectionParams) []engine.Effect {
			return []engine.Effect{{Name: "Deletes", Value: "every object of each release, its history", Tone: engine.EffectLost}}
		},
		Run: uninstallMany,
	})
}

// releaseTargets resolves a selection's releases for the confirmation, each once, in order.
func releaseTargets(s *engine.Session, refs []model.ObjectRef) ([]model.ObjectRef, error) {
	out := make([]model.ObjectRef, 0, len(refs))
	for _, r := range refs {
		t, err := targetOf(s, r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.String(), err)
		}
		if !slices.ContainsFunc(out, t[0].Same) {
			out = append(out, t[0])
		}
	}
	return out, nil
}

// uninstallMany implements helm.release.uninstallMany: the releases the user confirmed, one after
// the other, each bound to its confirmed revision; more than engine.DirectSelection as a job
// (manyjob.go). Each uninstall is journalled before the SDK runs, as one release's is: a crash in
// the middle leaves releases uninstalled, releases not attempted, and at most the one under way in
// the journal, which the next connect offers to finish (D-11).
func uninstallMany(ctx context.Context, s *engine.Session, p selectionParams) (any, error) {
	b, err := writableOn(s, refsContext(p.Refs)) // the selection's cluster, shown or not (D-69)
	if err != nil {
		return nil, err
	}
	if err := engine.CheckConfirmedContext(ctx, b.Context); err != nil {
		return nil, err
	}
	targets, err := releaseTargets(s, p.Refs)
	if err != nil {
		return nil, err
	}
	if err := engine.CheckConfirmedTargets(ctx, targets); err != nil {
		return nil, err
	}
	a := manyAction{
		id: uninstallManyID, label: labelDelete, done: "uninstalled", noun: "releases", b: b, targets: targets,
		do: func(ctx context.Context, ref model.ObjectRef) (model.ObjectRef, error) {
			return uninstallRelease(ctx, s, ref)
		},
		after: func(done []model.ObjectRef) {
			if len(done) > 0 {
				s.UpdateUI(func(u *engine.UIState) {
					u.Selected = engine.ApplySelection(u.Selected, done, engine.SelectRemove)
				})
			}
		},
	}
	return runMany(ctx, s, a, func(out manyOutcome) (any, error) {
		if len(out.failed) > 0 {
			return nil, &HelmUninstallManyError{Uninstalled: out.done, Failed: out.failed}
		}
		if len(out.done) == 1 {
			userToast(s, engine.LevelInfo, "Release "+out.done[0].Name+" uninstalled")
		} else {
			userToast(s, engine.LevelInfo, fmt.Sprintf("%d releases uninstalled", len(out.done)))
		}
		return HelmUninstallManyResult{Uninstalled: out.done}, nil
	})
}
