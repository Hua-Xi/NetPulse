package main

import (
	"context"
	"netpulse/internal/inventory"
	"netpulse/internal/l2radar"
	"netpulse/internal/mystery"
	"netpulse/internal/printer"
	"netpulse/internal/sitechecks"
)

func (a *App) printerAudit(ctx context.Context, r printer.Request) (printer.Report, error) {
	job, end, e := a.fieldJobs.begin(ctx, "printer")
	if e != nil {
		return printer.Report{}, e
	}
	defer end()
	return sitechecks.Printer(job, a.store, r)
}
func (a *App) PrinterAudit(r printer.Request) (printer.Report, error) {
	return a.printerAudit(a.ctx, r)
}
func (a *App) PrinterGuide(q string) []printer.GuideCase { return printer.Search(q) }
func (a *App) PrinterRepair(r printer.RepairRequest) error {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "printer")
	if e != nil {
		return e
	}
	defer end()
	return printer.Repair(ctx, r)
}
func (a *App) officeCheck(ctx context.Context, r mystery.Request) (mystery.Report, error) {
	job, end, e := a.fieldJobs.begin(ctx, "office")
	if e != nil {
		return mystery.Report{}, e
	}
	defer end()
	return mystery.Check(job, r)
}
func (a *App) OfficeCheck(r mystery.Request) (mystery.Report, error) { return a.officeCheck(a.ctx, r) }
func (a *App) DisconnectShare(path string, confirmed bool) error {
	return mystery.Disconnect(a.ctx, path, confirmed)
}
func (a *App) UDPDiscover(index int) (l2radar.Report, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "dhcp-udp")
	if e != nil {
		return l2radar.Report{}, e
	}
	defer end()
	return l2radar.ProbeUDP(ctx, index, 5)
}
func (a *App) AssetTimeline(offset int) ([]inventory.TimelineEntry, error) {
	return a.store.Timeline(a.ctx, 13, offset)
}
