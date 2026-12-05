//go:build !darwin

package main

import "github.com/guided-traffic/cogpit/internal/engine"

// newLoginItem returns none: start at login is built for the macOS app only (D-48). It is not
// built on Windows (a Run key or the Startup folder) or Linux (an XDG autostart file): there the
// Preferences row is not offered, rather than a switch that does nothing.
func newLoginItem() engine.LoginItem { return nil }
