package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
)

func scanCLI(args []string, out, errout io.Writer) error {
	f := flag.NewFlagSet("scan", flag.ContinueOnError)
	f.SetOutput(errout)
	preset := f.String("preset", "tcp", "实时 hosts/top100/top1000/camera/no_ping，单项 tcp/http/https/dns，离线 inventory/camera/hosts")
	targets := f.String("targets", "", "IP、域名、CIDR 或地址范围，多段用逗号或换行分隔")
	ports := f.String("ports", "", "批量可填端口列表和范围；单服务指定一个端口")
	file := f.String("import", "", "已有 Nmap XML 文件")
	export := f.String("export", "", "另存为新 XML/JSON/CSV/HTML 文件")
	exclude := f.String("exclude", "", "排除地址")
	skip := f.String("exclude-ports", "", "排除端口")
	timeout := f.Int("timeout", 0, "单服务超时毫秒")
	speed := f.Int("speed", 2, "T1–T4 速度档位")
	concurrency := f.Int("concurrency", 0, "最大在途探针，默认按档位")
	interval := f.Int("interval", 0, "整个任务的探针启动间隔毫秒")
	udp := f.Bool("udp", false, "附加常用 UDP 端口")
	noPing := f.Bool("no-ping", false, "跳过主机发现")
	if e := f.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return nil
		}
		return e
	}
	if f.NArg() > 0 {
		return errors.New("存在多余参数，请使用 scan -h")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var r scanner.Report
	var e error
	if *file != "" {
		fh, err := os.Open(*file)
		if err != nil {
			return err
		}
		defer fh.Close()
		b, err := io.ReadAll(io.LimitReader(fh, scanner.MaxBytes+1))
		if err != nil {
			return err
		}
		r, e = scanner.ImportXML(ctx, string(b))
		if e == nil {
			r, e = scanner.ImportFilter(*preset, scanner.Filter{Targets: *targets, Ports: *ports, Exclude: *exclude, ExcludePorts: *skip}, r)
		}
	} else if *preset == "hosts" || *preset == "top100" || *preset == "top1000" || *preset == "camera" || *preset == "no_ping" {
		st, err := storage.Open(filepath.Join(homeDir(), "history.db"))
		if err != nil {
			return err
		}
		defer st.Close()
		r, e = scanner.RunBatchWithHistory(ctx, scanner.BatchConfig{Targets: *targets, Ports: *ports, Exclude: *exclude, ExcludePorts: *skip, Preset: *preset, Speed: *speed, Concurrency: *concurrency, IntervalMS: *interval, TimeoutMS: *timeout, UDP: *udp, NoPing: *noPing}, nil, st.KnownOnline)
		if e == nil {
			e = st.MergeNames(ctx, &r)
		}
		if e == nil {
			e = st.SaveScan(ctx, r)
		}
	} else {
		if *exclude != "" || *skip != "" {
			return errors.New("排除筛选仅用于离线报告")
		}
		port, err := strconv.Atoi(*ports)
		if err != nil {
			return errors.New("单项核验需明确指定一个服务端口")
		}
		r, e = (scanner.ConnectEngine{}).Check(ctx, scanner.Endpoint{Target: *targets, Port: port, Protocol: *preset, TimeoutMS: *timeout})
	}
	if e != nil {
		return e
	}
	if *export != "" {
		format := strings.TrimPrefix(strings.ToLower(filepath.Ext(*export)), ".")
		b, err := scanner.Export(r, format)
		if err != nil {
			return err
		}
		dest, err := os.OpenFile(*export, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = dest.Write(b)
		closeErr := dest.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return json.NewEncoder(out).Encode(r)
}
