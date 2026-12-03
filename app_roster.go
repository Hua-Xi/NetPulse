package main

import (
	"encoding/base64"
	"errors"
	"net"
	"netpulse/internal/inventory"
	"time"

	"netpulse/internal/handover"
	"netpulse/internal/roster"
	"netpulse/internal/storage"
)

func (a *App) ComparePointRoster(text string, devices []roster.Device, observedAt string) (roster.Result, error) {
	if a.store == nil || len(devices) > 10000 {
		return roster.Result{}, errors.New("现场未打开或单次设备过多")
	}
	points, e := roster.Parse(text)
	if e != nil {
		return roster.Result{}, e
	}
	since, _ := time.Parse(time.RFC3339Nano, observedAt)
	media, e := handover.RosterMedia(a.ctx, a.store, since)
	if e != nil {
		return roster.Result{}, e
	}
	assets, e := a.store.Assets(a.ctx)
	if e != nil {
		return roster.Result{}, e
	}
	attachPointNames(devices, assets)
	return roster.Compare(points, devices, media), nil
}

func (a *App) SavePointLedger(entries []storage.PointEntry, observedAt string) error {
	return a.store.SavePointLedger(a.ctx, entries, observedAt)
}

// Only attach saved point names to an observed device using hardware identity.
// An address-only reply is insufficient to recover the previous occupant's name.
func attachPointNames(devices []roster.Device, assets []inventory.Asset) {
	byMAC, bySN := map[string][]int{}, map[string][]int{}
	mac := func(s string) string {
		m, e := net.ParseMAC(s)
		if e != nil {
			return ""
		}
		return m.String()
	}
	for i, a := range assets {
		if m := mac(a.Last.MAC); m != "" {
			byMAC[m] = append(byMAC[m], i)
		}
		if a.Serial != "" {
			bySN[a.Serial] = append(bySN[a.Serial], i)
		}
	}
	for i, d := range devices {
		m := mac(d.MAC)
		candidates := map[int]bool{}
		for _, id := range byMAC[m] {
			candidates[id] = true
		}
		for _, id := range bySN[d.Serial] {
			candidates[id] = true
		}
		if len(candidates) != 1 {
			continue
		}
		for id := range candidates {
			a := assets[id]
			if m != "" && a.Last.MAC != "" && mac(a.Last.MAC) != m || d.Serial != "" && a.Serial != "" && a.Serial != d.Serial {
				continue
			}
			devices[i].KnownNames = []string{a.Spot, a.Name}
		}
	}
}

func (a *App) ImportRosterExcel(encoded string) (string, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(4<<20) {
		return "", errors.New("Excel 文件超过 4 MiB")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("无法读取 Excel 文件")
	}
	return roster.FirstExcelColumn(data)
}
