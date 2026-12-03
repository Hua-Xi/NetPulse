//go:build !linux

package discovery

func readIPv6Neighbors(index int) []ipv6Neighbor { return nil }
