package main

import (
	"netpulse/internal/diag"
	"netpulse/internal/envcheck"
	"netpulse/internal/fieldtarget"
	"netpulse/internal/storage"
	"netpulse/internal/toolbox"
)

func (a *App) TargetBookmarks() ([]storage.TargetBookmark, error) {
	return a.store.TargetBookmarks(a.ctx)
}
func (a *App) SetTargetBookmark(target, note string, starred bool) error {
	return a.store.SetTargetBookmark(a.ctx, target, note, starred)
}
func (a *App) PhysicalProbeAddress(ipv6 bool) (fieldtarget.Selection, error) {
	return fieldtarget.Select(envcheck.Check(a.dataDir).Interfaces, ipv6, fieldtarget.IsPhysical)
}
func (a *App) MACVendor(input string) (string, error) {
	f, err := toolbox.MAC(input)
	if err != nil {
		return "", err
	}
	return diag.LookupVendor(f.Standard), nil
}
