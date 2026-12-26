package fyneui

import (
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"github.com/guided-traffic/cogpit/internal/engine"
	"github.com/guided-traffic/cogpit/internal/helm"
	"github.com/guided-traffic/cogpit/internal/model"
)

// The drawer of an object that was deleted while it was open (D-185): the drawer keeps the last
// detail it had, with a line under the title that says the object is gone and since when. What acts
// on the object is greyed, a Secret's shown values are masked. An object of the same
// name that comes back takes the drawer over; else it stays until the user closes it or opens
// another object. The engine's answer stays "missing": agents never read the last detail as the
// object's state.

// missingText is the line of an object the drawer never had a detail of.
const missingText = "This object is no longer in the cluster."

// goneReason is why an action of a deleted object is greyed and its values are read-only.
const goneReason = "the object no longer exists"

// gone reports whether the drawer shows the last detail of an object that no longer exists.
func (d *drawer) gone() bool { return !d.goneAt.IsZero() }

// known reports whether the drawer has a detail of ref to keep.
func (d *drawer) known(ref model.ObjectRef) bool {
	return d.last != nil && !d.last.Missing && !d.last.Loading && d.last.Ref.Same(ref)
}

// showGone keeps the last detail of ref, which the cluster no longer has.
func (d *drawer) showGone(ref model.ObjectRef) {
	if d.gone() {
		return
	}
	d.goneAt = d.sh.now()
	d.revealed, d.revealedLen = map[string]string{}, map[string]int{}
	d.dropRevealWant(nil)
	if sd := d.secretDataOf(ref); sd != nil {
		sd.maskAll()
	}
	d.last = lastDetail(d.last)
	d.missing.SetText(goneText(d.last) + " · last seen " + d.sh.timeFormat().FormatTime(d.goneAt))
	d.missingSel.Show()
	d.wash.Set("", 0) // the state it had is the pill's; the backdrop says how it is now
	d.showActions(ref, goneActions(d.acts))
	d.layoutHeader()
	d.rebuild()
}

// goneText says that the object is gone: deleted from the cluster, or, for what only Cogpit lists
// (a port forward, a chart), no longer there.
func goneText(m *engine.DetailModel) string {
	if m.NoEvents && m.Ref.Kind != helm.ReleaseKind {
		return "No longer there"
	}
	return "Deleted from the cluster"
}

// goneActions greys the actions that need the object; the name can still be copied.
func goneActions(acts []actionState) []actionState {
	out := slices.Clone(acts)
	for i := range out {
		if out[i].cmd.ID != copyNameID {
			out[i].reason = goneReason
		}
	}
	return out
}

// goneButton is a button of the deleted object's details (a port's Forward…, a Secret's Show), greyed
// as the title bar's actions are, its tooltip saying what it did and why it is greyed; an icon
// stands alone, without label's word.
func goneButton(sh *shell, icon fyne.Resource, label string) *tipButton {
	b := newTipButton(sh, icon, label+": "+goneReason, nil)
	if icon == nil {
		b.Text = label
	}
	b.Disable()
	return b
}

// goneAction is an item's action, greyed; nil for the action that is the value itself (a forward's
// link), which shows as plain text.
func (d *drawer) goneAction(a model.ItemAction) fyne.CanvasObject {
	switch {
	case a.Link:
		return nil
	case a.Icon:
		return goneButton(d.sh, commandIcon(a.Command), a.Label)
	default:
		return goneButton(d.sh, nil, a.Label)
	}
}

// goneKeyLine is the name line of a deleted Secret's key whose value is in no editor: its buttons
// read the value from the cluster, so they are greyed. The kept buttons stay for the Secret's return.
func (sd *secData) goneKeyLine(key string, show bool) fyne.CanvasObject {
	sh := sd.d.sh
	right := container.NewHBox()
	if show {
		right.Add(goneButton(sh, nil, showLabel))
		right.Add(goneButton(sh, commandIcon(copyNameID), "Copy"))
	}
	right.Add(goneButton(sh, iconBase64, b64Tip))
	return container.NewBorder(nil, nil, nil, right, sd.d.keyName(key))
}

// lastDetail is m without the sorting of its tables, which the engine does. m is not modified.
func lastDetail(m *engine.DetailModel) *engine.DetailModel {
	out := *m
	out.Sections = slices.Clone(m.Sections)
	for i := range out.Sections {
		if sec := &out.Sections[i]; sec.Table != nil && sec.Table.Sortable {
			t := *sec.Table
			t.Sortable = false
			sec.Table = &t
		}
	}
	return &out
}
