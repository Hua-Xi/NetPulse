package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/mactrace"
	"netpulse/internal/speedtest"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

func field080CLI(command string, args []string, out, errout io.Writer) error {
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(errout)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	enc := json.NewEncoder(out)
	switch command {
	case "mactrace", "ssl":
		target := f.String("target", "", "设备 IP / MAC（溯源）或 HTTPS 主机[:端口]（证书）")
		if err := f.Parse(args); err != nil {
			return err
		}
		if *target == "" || f.NArg() != 0 {
			return errors.New("请用 -target 指定单个目标")
		}
		if command == "ssl" {
			r, e := speedtest.SSL(ctx, *target)
			if e != nil {
				return e
			}
			return enc.Encode(r)
		}
		db, e := storage.Open(filepath.Join(homeDir(), "history.db"))
		if e != nil {
			return e
		}
		defer db.Close()
		r, e := mactrace.Run(ctx, db, *target)
		if e != nil {
			return e
		}
		return enc.Encode(r)
	case "speedtest":
		var cfg speedtest.Config
		f.StringVar(&cfg.Source, "source", "cloudflare", "cloudflare / ovh / custom")
		f.StringVar(&cfg.DownloadURL, "download", "", "自定义下载 URL")
		f.StringVar(&cfg.UploadURL, "upload", "", "自定义上传 URL，可留空")
		f.IntVar(&cfg.Seconds, "seconds", 5, "每个方向 1–15 秒")
		f.IntVar(&cfg.Streams, "streams", 2, "并发 1–4 路")
		f.BoolVar(&cfg.PublicIP, "public-ip", false, "同时向外部服务查询公网出口")
		dns := f.String("dns", "", "只对照系统、阿里、腾讯和 DoH 解析")
		sessions := f.Bool("sessions", false, "只统计本机连接")
		if e := f.Parse(args); e != nil {
			return e
		}
		if f.NArg() != 0 || (*sessions && *dns != "") {
			return errors.New("请只选择一种测速或检查方式")
		}
		if *sessions {
			ctx, end := context.WithTimeout(ctx, 5*time.Second)
			defer end()
			r, e := speedtest.Sessions(ctx)
			if e != nil {
				return e
			}
			return enc.Encode(r)
		}
		if *dns != "" {
			r, e := speedtest.DNS(ctx, *dns)
			if e != nil {
				return e
			}
			return enc.Encode(r)
		}
		r, e := speedtest.Run(ctx, cfg)
		if e != nil {
			return e
		}
		return enc.Encode(r)
	}
	return errors.New("未知子命令")
}
