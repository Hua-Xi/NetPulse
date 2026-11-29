//go:build !windows

package probeclock

import "time"

type Instant struct{ started time.Time }

func Now() Instant                      { return Instant{started: time.Now()} }
func Since(start Instant) time.Duration { return time.Since(start.started) }
