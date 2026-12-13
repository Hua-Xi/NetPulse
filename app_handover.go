package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/auditlog"
	"netpulse/internal/handover"
	"netpulse/internal/rectify"
)

func (a *App) projectName() (string, error) {
	if a.catalog == nil || a.store == nil {
		return "", errors.New("现场数据库未打开")
	}
	p, err := a.catalog.Project(a.ctx, a.siteID)
	return p.Name, err
}
func (a *App) HandoverView(cidr string) (handover.Report, error) {
	name, err := a.projectName()
	if err != nil {
		return handover.Report{}, err
	}
	return handover.Collect(a.ctx, a.store, name, strings.TrimSpace(cidr), a.catalog)
}
func (a *App) ChangeRectification(edit rectify.Edit) (rectify.Board, error) {
	if _, err := a.projectName(); err != nil {
		return rectify.Board{}, err
	}
	return handover.ChangeRectifications(a.ctx, a.store, edit, a.catalog)
}
func (a *App) HandoverStage(stage string) error {
	if _, err := a.projectName(); err != nil {
		return err
	}
	return handover.SaveStage(a.ctx, a.store, stage)
}
func (a *App) ExportHandover(cidr string) (string, error) {
	name, err := a.projectName()
	if err != nil {
		return "", err
	}
	r, err := a.HandoverView(cidr)
	if err != nil {
		return "", err
	}
	if !r.Review.HasContent {
		return "", errors.New("当前现场没有可交付的记录，请先采集证据或登记整改事项")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存甲方工程交付包", DefaultFilename: "NetPulse-工程交付.zip", Filters: []runtime.FileFilter{{DisplayName: "交付包", Pattern: "*.zip"}}})
	if err != nil || path == "" {
		return "", err
	}
	return path, handover.Archive(a.ctx, a.store, name, strings.TrimSpace(cidr), path, a.catalog)
}
func (a *App) ExportLabels(cidr string) (string, error) {
	r, err := a.HandoverView(cidr)
	if err != nil {
		return "", err
	}
	if len(r.Assets) == 0 {
		return "", errors.New("还没有资产点位，请先完成扫描入库")
	}
	b, err := handover.Labels(r)
	if err != nil {
		return "", err
	}
	return a.saveDocument("点位标签", "csv", b)
}
func (a *App) SensitiveEvents() ([]auditlog.Event, error) {
	if a.store == nil {
		return nil, errors.New("现场数据库未打开")
	}
	return auditlog.List(a.ctx, a.store)
}

// Record only fixed operation categories and outcomes. Raw commands and credentials never enter this path.
func (a *App) auditAction(ctx context.Context, kind string, actionErr error) error {
	if a.store == nil {
		return errors.Join(actionErr, errors.New("现场流水未写入，操作结果请现场核对"))
	}
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	if err := auditlog.Record(ctx, a.store, kind, actionErr == nil); err != nil {
		return errors.Join(actionErr, errors.New("操作已处理，但现场流水未保存，请核对设备后再操作"))
	}
	return actionErr
}
func (a *App) CameraEvidence(ip, switchIP, ifIndex, pse string) (handover.EvidenceCard, error) {
	if _, err := a.projectName(); err != nil {
		return handover.EvidenceCard{}, err
	}
	return handover.Evidence(a.ctx, a.store, ip, switchIP, ifIndex, pse)
}
func (a *App) SecurityBudget(input handover.Input) (handover.Estimate, error) {
	return handover.Calculate(input)
}
