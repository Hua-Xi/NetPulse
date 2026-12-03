package discovery

// InventoryONVIFProbe returns a fresh discovery message for a selected unicast peer.
func InventoryONVIFProbe() []byte {
	probes, err := probes()
	if err != nil {
		return nil
	}
	for _, p := range probes {
		if p.name == "ONVIF" {
			return p.data
		}
	}
	return nil
}
