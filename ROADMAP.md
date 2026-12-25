# Cogpit roadmap

Cogpit is stable and released as 1.x with semantic versioning
([D-182](docs/developer/decisions.md#d-182-stable-at-100-without-a-parity-target)). Every release
ships for all three systems ([releasing › What gets built](docs/developer/releasing.md#what-gets-built)):

| System | Package | Updates |
|---|---|---|
| macOS 13 and later, Apple silicon | signed, notarized disk image | Sparkle ([D-4](docs/developer/decisions.md#d-4-packaging-and-updates)) |
| Debian 13, Ubuntu 24.04 and later, amd64 and arm64 | `.deb` from Cogpit's APT repository ([D-108](docs/developer/decisions.md#d-108-cogpit-for-linux-a-deb-and-an-apt-repository-on-pages)) | apt |
| Windows 10 1809 and later, x64 | NSIS setup ([D-111](docs/developer/decisions.md#d-111-cogpit-for-windows-an-nsis-setup-and-winsparkle)) | WinSparkle |

What Cogpit does: [usage](docs/developer/usage.md); how it is built:
[architecture](docs/developer/architecture.md); its decisions:
[decisions](docs/developer/decisions.md).

## Open

Cogpit's own open features and checks, by area. Bugs are reported on GitHub. An item goes in the
change that closes it.

- **Linux:** `cogpit://` links and Start at login; a person's check on a desktop (polkit's password
  dialog, Restart to Update, an update through the Software Updater, X11 and Wayland, the arm64
  package on arm64 hardware); the system's file dialogs.
- **Windows:** `cogpit://` links and Start at login; Authenticode once signing material exists
  ([H-139](docs/security/updates.md#h-139-the-windows-setup-is-not-signed-with-authenticode)); an
  install for every user through UAC (`/allusers`); the terminal checked in a real window
  ([D-1](docs/developer/decisions.md#d-1-ui-toolkit)'s S5); the arm64 setup, winget, Scoop; the
  system's file dialogs.
- **Releases:** an SBOM and signed checksums.
- **Authentication:** `kubectl oidc-login`, interactive exec plugins, the legacy `oidc` provider.
- **Helm:** OCI registries and `helm registry login`
  ([H-29](docs/security/credentials.md#h-29-authenticated-helm-repositories)); an offline preview
  of an agent's Helm upgrade
  ([H-30](docs/security/trust-boundaries.md#h-30-chart-provenance-is-not-verified),
  [H-31](docs/security/privilege-footprint.md#h-31-an-agents-helm-values-can-copy-what-lookup-reads)).
- **Metrics:** the drawer's metrics ⋮ menu; a namespace-limited user's pod history
  ([D-39](docs/developer/decisions.md#d-39-pod-metrics-for-a-user-who-may-list-pods-in-some-namespaces-only)).
- **Terminals and editor:** a theme and font family of the terminals' own; the editor's minimap and
  font family; the terminal's kubectl through the cluster's proxy; kubectl mirror presets.
- **Port forwarding:** `portforward.edit` runs no access review.
- **Performance:** the budgets that need a real window, P3, P6 and P7, measured
  ([testing › Performance budgets](docs/developer/testing.md#performance-budgets)).
- **Built-in agent:** an opt-in CI run of `TestLiveEndpoint` against a LiteLLM endpoint (a virtual
  key as a GitHub secret, with the owner's OK); a real Open WebUI to test against.
- **Several windows** ([D-52](docs/developer/decisions.md#d-52-several-windows)): postponed, the
  design questions open.
- **Upstream** ([D-14](docs/developer/decisions.md#d-14-terminal-widget)): the terminal's scroll
  support ([fyne-io/terminal#147](https://github.com/fyne-io/terminal/pull/147)) is merged without
  the fixes offered in [andydotxyz/terminal#2](https://github.com/andydotxyz/terminal/pull/2), which
  need a pull request against upstream's master; then Cogpit's copy moves to that master, and the
  patches not offered yet follow ([PATCHES.md](third_party/fyne-terminal/PATCHES.md)).
- **Fyne 2.8.5:** Cogpit builds with 2.8.2. 2.8.5 has the fixes for the drag
  ([fyne#6629](https://github.com/fyne-io/fyne/pull/6629)), the preferences' save at quit
  ([fyne#6633](https://github.com/fyne-io/fyne/pull/6633)) and the font cache
  ([fyne#6620](https://github.com/fyne-io/fyne/pull/6620)); the stop hook's
  ([fyne#6635](https://github.com/fyne-io/fyne/pull/6635)) is in Fyne's `develop`, in no release, so
  the quit bound stays ([D-136](docs/developer/decisions.md#d-136-the-quit-bound)).

## Not planned

- The cloud providers' credential plugins and account integrations on EKS, GKE and AKS, Lens's
  Security Center, cost monitoring and Teamwork
  ([D-9](docs/developer/decisions.md#d-9-scope-against-lenss-paid-and-vendor-features)); external
  extensions ([D-5](docs/developer/decisions.md#d-5-extensions)).
- Pasting a kubeconfig ([D-21](docs/developer/decisions.md#d-21-pasting-a-kubeconfig)); an
  Applications view ([D-147](docs/developer/decisions.md#d-147-no-applications-view)).
- The universal (Intel) app and a Homebrew cask
  ([D-4](docs/developer/decisions.md#d-4-packaging-and-updates)).
