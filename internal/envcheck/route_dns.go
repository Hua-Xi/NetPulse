package envcheck

// InterfaceDNS reads the adapter DNS configuration without running the rest of Check.
func InterfaceDNS(indices []int) map[int][]string {
	adapters := make([]Adapter, len(indices))
	for i, index := range indices {
		adapters[i].Index = index
	}
	_ = enrichInterfaces(adapters)
	out := make(map[int][]string, len(indices))
	for _, a := range adapters {
		out[a.Index] = a.DNS
	}
	return out
}
