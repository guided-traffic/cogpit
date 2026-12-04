package fyneui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"

	"github.com/guided-traffic/cogpit/internal/engine"
	"github.com/guided-traffic/cogpit/internal/model"
	"github.com/guided-traffic/cogpit/internal/testkit"
)

// The Debug dialog (D-102) over the real engine: it is the confirmation (the engine's own does not
// ask again), its image an ordinary entry prefilled with the Preferences' image, its target the
// pod's containers with the first preselected; a pod replaced while it is open is refused; the
// pod's menus offer Debug after Shell and its ephemeral containers to Logs, Shell and Attach.
// PNGs: debug_dialog_{dark,light}.png.

// debugWriter records the debug containers added and adds them to the source, as the API server
// would, so that the pod's watch brings them.
type debugWriter struct {
	quietWriter
	src   *testkit.MemorySource
	mu    sync.Mutex
	pods  map[string]*unstructured.Unstructured // the source's pods as this writer last set them
	added []corev1.EphemeralContainer
	uids  []string
}

func (w *debugWriter) AddEphemeralContainer(_ context.Context, _, pod, uid string, ec corev1.EphemeralContainer) error {
	raw, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&ec)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.added = append(w.added, ec)
	w.uids = append(w.uids, uid)
	obj := w.pods[pod].DeepCopy()
	spec := obj.Object["spec"].(map[string]any)
	specs, _ := spec["ephemeralContainers"].([]any)
	spec["ephemeralContainers"] = append(specs, raw)
	w.pods[pod] = obj
	w.src.Set(testkit.PodsGVR, obj)
	return nil
}

func (w *debugWriter) calls() ([]corev1.EphemeralContainer, []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.added), slices.Clone(w.uids)
}

var debugWeb1 = model.ObjectRef{Context: "kind-cogpit", Kind: "pods", Namespace: "shop", Name: "web-1"}

// openDebug opens the Debug dialog on web-1 as its drawer's toolbar or row menu does (runAction
// with the evaluated action and its Prefill) and waits for it.
func openDebug(t *testing.T, sh *shell, w fyne.Window, q *mainQueue) {
	t.Helper()
	for _, a := range sh.evaluateActions(debugWeb1, sh.containersFor(debugWeb1)) {
		if a.cmd.ID == engine.DebugCommand {
			if a.reason != "" {
				t.Fatalf("Debug is greyed: %s", a.reason)
			}
			sh.runAction(a, debugWeb1, "")
			q.until(t, "the Debug dialog", func() bool { return findButton(w, "Debug") != nil })
			return
		}
	}
	t.Fatal("no Debug among the pod's actions")
}

// dialogEntry, dialogSelect and dialogProfile are the dialog's image entry, target select and
// profile select.
func dialogEntry(t *testing.T, w fyne.Window) *widget.Entry {
	t.Helper()
	es := entriesIn(w.Canvas().Overlays().Top())
	if len(es) != 1 {
		t.Fatalf("%d entries in the dialog", len(es))
	}
	return es[0]
}

func dialogSelect(t *testing.T, w fyne.Window) *selectField {
	t.Helper()
	return dialogSelectWith(t, w, debugNoTarget)
}

func dialogProfile(t *testing.T, w fyne.Window) *selectField {
	t.Helper()
	return dialogSelectWith(t, w, engine.DebugGeneral.Label())
}

// dialogSelectWith is the dialog's one select that offers option.
func dialogSelectWith(t *testing.T, w fyne.Window, option string) *selectField {
	t.Helper()
	ss := findAll[*selectField](w.Canvas().Overlays().Top())
	if len(ss) != 2 {
		t.Fatalf("%d selects in the dialog", len(ss))
	}
	for _, s := range ss {
		if slices.Contains(s.Options, option) {
			return s
		}
	}
	t.Fatalf("no select offers %q", option)
	return nil
}

// dialogRights is the text of the dialog's Rights row.
func dialogRights(w fyne.Window) string {
	for _, p := range findAll[*paragraph](w.Canvas().Overlays().Top()) {
		if strings.HasPrefix(p.text, "user ") || strings.HasPrefix(p.text, "the image's user") {
			return p.text
		}
	}
	return ""
}

func debugShell(t *testing.T, mode ThemeMode) (*shell, fyne.Window, *mainQueue, *engine.Session, *debugWriter, *testkit.MemorySource) {
	t.Helper()
	src := ephemeralFixture()
	writer := &debugWriter{src: src, pods: ephemeralPods()}
	s := ephemeralEngine(t, src, writer)
	sh, w, q := newEngineShell(t, s, Options{AutoConnect: "kind-cogpit", Theme: mode})
	q.until(t, "the connection", func() bool { return sh.ui.Connection.State == engine.Connected && len(sh.kinds) > 0 })
	mustDispatch(t, s, "ui.openView", map[string]any{"view": "pods"})
	q.until(t, "the pods", func() bool { return sh.view.snap != nil && sh.view.snap.View == "pods" && len(sh.view.snap.Rows) == 5 })
	return sh, w, q, s, writer, src
}

func renderDebugDialog(t *testing.T, mode ThemeMode, name string) {
	sh, w, q, _, _, _ := debugShell(t, mode)
	mustDispatch(t, sh.sess, "ui.select", map[string]any{"refs": []model.ObjectRef{debugWeb1}})
	q.until(t, "the drawer", func() bool { return sh.drawer.last != nil && sh.drawer.last.Ref.Name == "web-1" })
	openDebug(t, sh, w, q)
	savePNG(t, w, name)
}

func TestRenderDebugDialogDark(t *testing.T) {
	renderDebugDialog(t, ThemeDark, "debug_dialog_dark.png")
}

// TestRenderDebugAgentConfirmation: an agent's Debug asks with the engine's confirmation, the same
// rows as the window's dialog, and adds nothing when the user cancels. PNG:
// confirm_debug_agent_dark.png.
func TestRenderDebugAgentConfirmation(t *testing.T) {
	sh, w, q, s, writer, _ := debugShell(t, ThemeDark)
	done := make(chan error, 1)
	go func() {
		_, err := s.Dispatch(context.Background(), engine.Invocation{ID: engine.DebugCommand,
			Params: mustJSON(t, map[string]any{"ref": debugWeb1, "target": "app"}), Origin: engine.OriginExternalAgent})
		done <- err
	}()
	q.until(t, "the confirmation", func() bool { return sh.confirmer.current != nil })
	savePNG(t, w, "confirm_debug_agent_dark.png")
	test.Tap(sh.confirmer.current.cancel)
	if err := <-done; err == nil {
		t.Error("a cancelled agent's Debug ran")
	}
	if added, _ := writer.calls(); len(added) != 0 {
		t.Errorf("a cancelled Debug added %+v", added)
	}
}

// TestDebugDialogIsTheConfirmation: the dialog starts from the Preferences' image, shown by its
// short name (R30), and the pod's first container; the user edits the image and picks the other
// container; Debug adds exactly that to the pod the dialog showed, without a second dialog, and the
// Attach tab opens on it.
func TestDebugDialogIsTheConfirmation(t *testing.T) {
	sh, w, q, s, writer, _ := debugShell(t, ThemeDark)
	openDebug(t, sh, w, q)
	image, target := dialogEntry(t, w), dialogSelect(t, w)
	if image.Text != engine.DefaultDebugImageName || target.Selected != "app" || !slices.Equal(target.Options, []string{"app", "envoy", debugNoTarget}) {
		t.Fatalf("starts with %q, target %q of %v", image.Text, target.Selected, target.Options)
	}
	if b := findButton(w, "Debug"); b == nil || b.Disabled() {
		t.Fatal("Debug is not armed")
	}
	if pr := dialogProfile(t, w); pr.Selected != "General" || !slices.Equal(pr.Options, []string{"General", "Restricted", "Netadmin"}) ||
		dialogRights(w) != "the image's user, the runtime's default capabilities" {
		t.Errorf("profile %q of %v, rights %q", pr.Selected, pr.Options, dialogRights(w))
	}
	image.SetText("registry.example/tools:2")
	target.SetSelected("envoy")
	q.drain()
	test.Tap(findButton(w, "Debug"))
	q.until(t, "the container", func() bool { added, _ := writer.calls(); return len(added) == 1 })
	added, uids := writer.calls()
	if ec := added[0]; ec.Image != "registry.example/tools:2" || ec.TargetContainerName != "envoy" || !ec.Stdin || !ec.TTY ||
		ec.SecurityContext != nil || !slices.Equal(uids, []string{"uid-shop-web-1"}) {
		t.Errorf("added %+v to %v", ec, uids)
	}
	if sh.confirmer.current != nil {
		t.Error("the engine's confirmation asked again")
	}
	q.until(t, "the Attach tab", func() bool {
		u := s.UIState()
		tab, ok := u.DockTab(u.ActiveDock)
		return ok && tab.Type == engine.DockAttach && tab.Container == added[0].Name
	})
}

// TestDebugDialogEmptyImageAndNoTarget: Debug stays disabled while the image is empty; None adds
// a container without a target.
func TestDebugDialogEmptyImageAndNoTarget(t *testing.T) {
	sh, w, q, _, writer, _ := debugShell(t, ThemeLight)
	openDebug(t, sh, w, q)
	image := dialogEntry(t, w)
	image.SetText("  ")
	q.drain()
	if !findButton(w, "Debug").Disabled() {
		t.Error("Debug is enabled without an image")
	}
	image.SetText("busybox:1.37")
	dialogSelect(t, w).SetSelected(debugNoTarget)
	q.drain()
	test.Tap(findButton(w, "Debug"))
	q.until(t, "the container", func() bool { added, _ := writer.calls(); return len(added) == 1 })
	if added, _ := writer.calls(); added[0].TargetContainerName != "" || added[0].Image != "busybox:1.37" {
		t.Errorf("added %+v", added[0])
	}
}

// TestDebugDialogRefusesAReplacedPod: a pod created again under the name while the dialog was open
// is not debugged; the refusal says why.
func TestDebugDialogRefusesAReplacedPod(t *testing.T) {
	sh, w, q, _, writer, src := debugShell(t, ThemeDark)
	openDebug(t, sh, w, q)
	again := ephemeralPods()["web-1"]
	again.SetUID(types.UID("uid-shop-web-1-again"))
	src.Set(testkit.PodsGVR, again)
	q.until(t, "the new pod in the cache", func() bool {
		o, err := sh.sess.Lookup(debugWeb1)
		return err == nil && o.GetUID() == "uid-shop-web-1-again"
	})
	test.Tap(findButton(w, "Debug"))
	q.until(t, "the refusal", func() bool { return strings.Contains(toastTexts(sh), errPodReplacedWhileOpen.Error()) })
	if added, _ := writer.calls(); len(added) != 0 {
		t.Errorf("a replaced pod was debugged: %+v", added)
	}
	if sh.confirmer.current != nil {
		t.Error("the engine asked again after the refusal")
	}
}

// TestPodMenusOfferDebugAndEphemeralContainers: Debug sits after Shell in a pod's row menu; Logs,
// Shell and Attach offer its ephemeral containers after the others.
func TestPodMenusOfferDebugAndEphemeralContainers(t *testing.T) {
	sh, _, _, _, _, _ := debugShell(t, ThemeDark)
	ref := model.ObjectRef{Context: "kind-cogpit", Kind: "pods", Namespace: "shop", Name: "web-0"}
	acts := sh.evaluateActions(ref, sh.containersFor(ref))
	var ids []string
	for _, a := range acts {
		ids = append(ids, a.cmd.ID)
	}
	if i, j := slices.Index(ids, "pod.shell"), slices.Index(ids, engine.DebugCommand); i < 0 || j != i+1 {
		t.Errorf("actions %v: Debug is not right after Shell", ids)
	}
	want := []string{"app", "envoy", "dnscheck", "debugger", "debugger-x7k2q"}
	for _, a := range acts {
		if a.cmd.TakesContainer() && !slices.Equal(a.containers, want) {
			t.Errorf("%s offers %v, want %v", a.cmd.ID, a.containers, want)
		}
	}
	items := sh.actionItems(ref, acts)
	for _, it := range items {
		if it.Label == "Logs" && (it.ChildMenu == nil || len(it.ChildMenu.Items) != len(want)) {
			t.Errorf("Logs' submenu %+v", it.ChildMenu)
		}
	}
}

// dialogDigest is the dialog's Digest row's text, "" without one.
func dialogDigest(w fyne.Window) string {
	for _, p := range findAll[*paragraph](w.Canvas().Overlays().Top()) {
		if strings.HasPrefix(p.text, "sha256:") || strings.HasPrefix(p.text, "none: a floating tag") {
			return p.text
		}
	}
	return ""
}

// TestDebugDialogShortNamePinBehind (the owner's R30: the short name, the pin behind it): the field
// shows the default's short name (nicolaka/netshoot:<tag>) and the Digest row the default's digest; left so, Debug adds the
// pinned image; a changed name shows as a floating tag, and the short name typed back brings the
// pin back.
func TestDebugDialogShortNamePinBehind(t *testing.T) {
	sh, w, q, _, writer, _ := debugShell(t, ThemeDark)
	openDebug(t, sh, w, q)
	image := dialogEntry(t, w)
	at := strings.LastIndex(engine.DefaultDebugImage, "@")
	if image.Text != engine.DefaultDebugImageName || dialogDigest(w) != engine.DefaultDebugImage[at+1:] {
		t.Fatalf("field %q, digest %q", image.Text, dialogDigest(w))
	}
	image.SetText("nicolaka/netshoot:latest") // never the default's tag
	q.drain()
	if d := dialogDigest(w); !strings.HasPrefix(d, "none: a floating tag") {
		t.Errorf("a changed name's digest row %q", d)
	}
	image.SetText(engine.DefaultDebugImageName)
	q.drain()
	if d := dialogDigest(w); d != engine.DefaultDebugImage[at+1:] {
		t.Errorf("the short name typed back: digest row %q", d)
	}
	test.Tap(findButton(w, "Debug"))
	q.until(t, "the container", func() bool { added, _ := writer.calls(); return len(added) == 1 })
	if added, _ := writer.calls(); added[0].Image != engine.DefaultDebugImage {
		t.Errorf("added %q, want the pinned %q", added[0].Image, engine.DefaultDebugImage)
	}
}

// TestDebugDialogRestricted: picking Restricted shows what it grants, the user the target's or
// nobody; Debug adds the container with that security context, without a second dialog.
func TestDebugDialogRestricted(t *testing.T) {
	sh, w, q, _, writer, _ := debugShell(t, ThemeDark)
	openDebug(t, sh, w, q)
	user := engine.DebugUser(engine.DebugUsers(ephemeralPods()["web-1"]), "app")
	dialogProfile(t, w).SetSelected("Restricted")
	q.drain()
	if got, want := dialogRights(w), fmt.Sprintf("user %d, no capabilities, no privilege escalation, seccomp RuntimeDefault", user); got != want {
		t.Errorf("rights %q, want %q", got, want)
	}
	test.Tap(findButton(w, "Debug"))
	q.until(t, "the container", func() bool { added, _ := writer.calls(); return len(added) == 1 })
	added, _ := writer.calls()
	if sc := added[0].SecurityContext; sc == nil || sc.RunAsUser == nil || *sc.RunAsUser != user || sc.Capabilities == nil ||
		!slices.Equal(sc.Capabilities.Drop, []corev1.Capability{"ALL"}) {
		t.Errorf("security context %+v", sc)
	}
	if sh.confirmer.current != nil {
		t.Error("the engine's confirmation asked again")
	}
}
