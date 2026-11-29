package wifi

import (
	"fmt"
	"golang.org/x/sys/windows"
	"testing"
	"unsafe"
)

func TestWin64WirelessLayout(t *testing.T) {
	// wlanapi.h: WLAN_BSS_LIST, WLAN_BSS_ENTRY, WLAN_INTERFACE_INFO and WLAN_CONNECTION_ATTRIBUTES.
	var b bssEntry
	var c attributes
	for name, pair := range map[string][2]uintptr{"ssid": {unsafe.Sizeof(ssid{}), 36}, "bss": {unsafe.Sizeof(b), 360}, "first bss": {unsafe.Offsetof(bssList{}.First), 8}, "bssid": {unsafe.Offsetof(b.MAC), 40}, "rssi": {unsafe.Offsetof(b.RSSI), 56}, "timestamp": {unsafe.Offsetof(b.Timestamp), 72}, "center": {unsafe.Offsetof(b.Frequency), 92}, "ie offset": {unsafe.Offsetof(b.IEOffset), 352}, "iface": {unsafe.Sizeof(adapter{}), 532}, "first iface": {unsafe.Offsetof(interfaceList{}.First), 8}, "association": {unsafe.Sizeof(association{}), 68}, "assoc bssid": {unsafe.Offsetof(association{}.MAC), 40}, "assoc quality": {unsafe.Offsetof(association{}.Quality), 56}, "connection": {unsafe.Sizeof(c), 604}, "association offset": {unsafe.Offsetof(c.Link), 520}, "security offset": {unsafe.Offsetof(c.Security), 588}} {
		if pair[0] != pair[1] {
			t.Errorf("%s: %v", name, pair)
		}
	}
}
func TestLocationPrivacy(t *testing.T) {
	var r Report
	if !degraded(&r, fmt.Errorf("wlan: %w", windows.ERROR_ACCESS_DENIED)) || !r.LocationDenied || r.Note != locationNote {
		t.Fatal(r)
	}
	var s Report
	if !degraded(&s, windows.ERROR_SERVICE_NOT_ACTIVE) || s.LocationDenied || s.Note == "" {
		t.Fatal(s)
	}
}
