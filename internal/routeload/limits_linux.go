// SPDX-License-Identifier: GPL-3.0-only

package routeload

import "syscall"

func maxClientHolds() int {
	const reserve = 200
	var limit syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit) != nil || limit.Cur >= 9000+reserve {
		return 9000
	}
	return max(0, int(limit.Cur)-reserve)
}
