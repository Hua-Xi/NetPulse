package main

import (
	"context"
	"errors"
	"netpulse/internal/mactrace"
	"netpulse/internal/speedtest"
	"netpulse/internal/switchcli"
	"netpulse/internal/vault"
	"time"
)

func (a *App) TraceMAC(target string) (mactrace.Report, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "mactrace")
	if e != nil {
		return mactrace.Report{}, e
	}
	defer end()
	if a.store == nil {
		return mactrace.Report{}, errors.New("现场数据库未打开")
	}
	return mactrace.Run(ctx, a.store, target)
}
func (a *App) Broadband(c speedtest.Config) (speedtest.Result, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "broadband")
	if e != nil {
		return speedtest.Result{}, e
	}
	defer end()
	return speedtest.Run(ctx, c)
}
func (a *App) CompareDNS(domain string) ([]speedtest.DNSResult, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "dnscompare")
	if e != nil {
		return nil, e
	}
	defer end()
	return speedtest.DNS(ctx, domain)
}
func (a *App) CheckCertificate(target string) (speedtest.Certificate, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "ssl")
	if e != nil {
		return speedtest.Certificate{}, e
	}
	defer end()
	return speedtest.SSL(ctx, target)
}
func (a *App) SocketSummary() (speedtest.SessionReport, error) {
	ctx, stop := context.WithTimeout(a.ctx, 5*time.Second)
	defer stop()
	return speedtest.Sessions(ctx)
}
func (a *App) TranslateSwitchLines(lines []string) ([]switchcli.LogTranslation, error) {
	if len(lines) > 40 {
		return nil, errors.New("每次最多翻译 40 行")
	}
	out := make([]switchcli.LogTranslation, 0, len(lines))
	for _, line := range lines {
		if len(line) > 8192 {
			return nil, errors.New("单条日志过长")
		}
		out = append(out, switchcli.TranslateLog(line))
	}
	return out, nil
}

// Only observations leave this binding. Saved configurations are opened in memory for the current project.
func (a *App) AuditSwitchConfigs(ids []string, local []switchcli.ConfigInput, links []switchcli.TrunkLink) ([]switchcli.Finding, error) {
	if len(ids)+len(local) < 1 || len(ids)+len(local) > 8 {
		return nil, errors.New("请选择 1–8 份配置")
	}
	if len(links) > 32 {
		return nil, errors.New("一次最多对照 32 对上联")
	}
	for _, v := range local {
		if len(v.Text) > 2<<20 {
			return nil, errors.New("每份配置最多 2 MiB")
		}
	}
	for _, id := range ids {
		if a.store == nil {
			return nil, errors.New("现场数据库未打开")
		}
		var meta ConfigBackup
		var sealed []byte
		if err := a.store.Document(a.ctx, configBackups, id, &meta); err != nil {
			return nil, errors.New("未找到所选现场快照")
		}
		if err := a.store.Document(a.ctx, "switch-snapshot-cipher", id, &sealed); err != nil {
			return nil, errors.New("读取加密快照失败")
		}
		raw, e := vault.Open(sealed)
		if e != nil {
			return nil, errors.New("当前用户无法解密配置快照")
		}
		if len(raw) > 2<<20 {
			clear(raw)
			return nil, errors.New("每份配置最多 2 MiB")
		}
		local = append(local, switchcli.ConfigInput{Name: meta.Device, Text: string(raw)})
		clear(raw)
	}
	return switchcli.Audit(local, links)
}
