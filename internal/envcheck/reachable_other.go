//go:build !windows

package envcheck

import "context"

func ReachableNeighbors(context.Context) map[string]bool { return nil }
