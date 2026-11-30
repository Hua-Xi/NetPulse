//go:build !windows

package ai

import "net"

// Non-Windows builds select the route by binding the adapter's source address.
func pinInterface(*net.Dialer, int) {}
