package traffic

import (
	"golang.org/x/sys/windows"
	"net"
)

func counters() (map[int]counter, error) {
	n, e := net.Interfaces()
	if e != nil {
		return nil, e
	}
	r := map[int]counter{}
	var last error
	for _, v := range n {
		if v.Flags&net.FlagUp == 0 {
			continue
		}
		row := windows.MibIfRow2{InterfaceIndex: uint32(v.Index)}
		if e = windows.GetIfEntry2Ex(0, &row); e != nil {
			last = e
			continue
		}
		r[v.Index] = counter{v.Name, row.InterfaceLuid, row.InOctets, row.OutOctets, row.InUcastPkts + row.InNUcastPkts, row.OutUcastPkts + row.OutNUcastPkts}
	}
	if len(r) == 0 && last != nil {
		return nil, last
	}
	return r, nil
}
