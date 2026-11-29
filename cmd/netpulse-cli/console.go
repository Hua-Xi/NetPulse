package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/capture"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"netpulse/internal/switchcli"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

func consoleCLI(cmd string, args []string, out, errout io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(errout)
	if cmd == "capture" {
		var cfg capture.Config
		f.IntVar(&cfg.Interface, "interface", 0, "本机网卡索引")
		f.IntVar(&cfg.Seconds, "seconds", 60, "采集秒数 1–60")
		f.StringVar(&cfg.Filter, "filter", "all", "all/http/https/dns/arp/dhcp/icmp/rtsp，可逗号组合")
		f.StringVar(&cfg.IP, "ip", "", "单 IP 筛选")
		f.IntVar(&cfg.Port, "port", 0, "单端口筛选")
		path := f.String("out", "", "保存原始 PCAPNG 文件")
		if e := f.Parse(args); e != nil {
			return e
		}
		r, e := capture.Run(ctx, cfg)
		if e != nil {
			return e
		}
		if *path != "" {
			var buf bytes.Buffer
			if e = capture.WriteNG(&buf, r); e != nil {
				return e
			}
			if e = projectio.Write(*path, buf.Bytes()); e != nil {
				return e
			}
		}
		return json.NewEncoder(out).Encode(r)
	}
	if len(args) > 0 && args[0] == "manual" {
		return manualCLI(args[1:], out, errout)
	}
	if len(args) == 1 && args[0] == "ports" {
		p, e := switchcli.Ports()
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(p)
	}
	if len(args) == 0 || args[0] != "run" {
		return errors.New("用法：switch ports 或 switch run -h")
	}
	addr := f.String("target", "", "已配对的 SSH 主机:端口")
	user := f.String("user", "", "凭据库中的用户名")
	vendor := f.String("vendor", "cisco", "cisco/huawei/h3c/ruijie")
	task := f.String("task", "interfaces", "interfaces/optics/mac/arp/logs/tdr-result")
	port := f.String("port", "", "交换机物理接口名")
	input := f.String("parse", "", "离线解析 TDR 回显文件")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if *input != "" {
		file, e := os.Open(*input)
		if e != nil {
			return e
		}
		defer file.Close()
		b, e := io.ReadAll(io.LimitReader(file, (512<<10)+1))
		if e != nil {
			return e
		}
		if len(b) > 512<<10 {
			return errors.New("回显文件上限 512 KiB")
		}
		return json.NewEncoder(out).Encode(switchcli.ParseTDR(string(b)))
	}
	if *task == "tdr" || *task == "backup" {
		return errors.New("此入口仅提供只读巡检与测距结果")
	}
	lines, e := switchcli.Plan(*vendor, *task, *port)
	if e != nil {
		return e
	}
	db, e := storage.Open(filepath.Join(homeDir(), "history.db"))
	if e != nil {
		return e
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	s, e := switchcli.Connect(ctx, switchcli.Config{Protocol: "ssh", Address: *addr, User: *user}, "", db)
	if e != nil {
		return e
	}
	defer s.Close()
	if e = s.Ready(ctx); e != nil {
		return e
	}
	raw, e := s.Execute(ctx, lines, true)
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(map[string]any{"output": raw, "pairs": switchcli.ParseTDR(raw)})
}
