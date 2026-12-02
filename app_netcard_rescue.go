package main

import (
	"errors"
	"netpulse/internal/auditlog"
	"netpulse/internal/netcard"
)

func (a *App) NetcardRescueState(index int, id string) (netcard.RescueState, error) {
	return a.netcard.RescueState(a.ctx, a.catalog, index, id)
}
func (a *App) NetcardHosts() (netcard.HostsView, error) { return a.netcard.Hosts() }
func (a *App) NetcardRescue(r netcard.RescueRequest, confirmed bool) error {
	kind, ok := auditlog.RescueKind(r.Action)
	if !ok {
		return errors.New("未知急救操作，请刷新窗口")
	}
	if !confirmed {
		return errors.New("请在对话框中确认本次操作")
	}
	if a.store == nil {
		return errors.New("现场流水数据库不可用，已取消操作")
	}
	err := a.netcard.Rescue(a.ctx, a.catalog, r, confirmed)
	return a.auditAction(a.ctx, kind, err)
}

func (a *App) NetcardEngineeringProfiles() ([]netcard.EngineeringProfile, error) {
	return netcard.EngineeringProfiles(a.ctx, a.catalog)
}
func (a *App) NetcardSaveEngineeringProfile(profile netcard.EngineeringProfile, confirmed bool) error {
	return a.netcard.SaveEngineeringProfile(a.ctx, a.catalog, profile, confirmed)
}
func (a *App) NetcardApplyEngineeringProfile(index int, id string, profile netcard.EngineeringProfile, confirmed bool) (string, error) {
	if !confirmed || a.store == nil {
		return "", errors.New("请确认操作并检查现场流水存储")
	}
	report, err := a.netcard.ApplyEngineeringProfile(a.ctx, a.catalog, index, id, profile, confirmed)
	return report, a.auditAction(a.ctx, "nic", err)
}

func (a *App) NetcardRefreshAPIPADHCP(index int, id string, confirmed bool) (string, error) {
	if !confirmed || a.store == nil {
		return "", errors.New("请确认操作并检查现场流水存储")
	}
	report, err := a.netcard.RefreshAPIPADHCP(a.ctx, a.catalog, index, id, confirmed)
	return report, a.auditAction(a.ctx, "nic", err)
}
