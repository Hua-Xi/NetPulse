// SPDX-License-Identifier: GPL-3.0-only

//go:build !linux

package routeload

func maxClientHolds() int {
	return 9000
}
