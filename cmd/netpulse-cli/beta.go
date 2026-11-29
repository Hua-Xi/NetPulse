package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"netpulse/internal/cctv"
	"netpulse/internal/handover"
	"netpulse/internal/perf"
	"netpulse/internal/storage"
	"netpulse/internal/traffic"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
)

func betaCLI(cmd string, args []string, out, errout io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	enc := json.NewEncoder(out)
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(errout)
	parse := func(a []string) error {
		if e := f.Parse(a); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("参数格式无效")
		}
		return nil
	}
	switch cmd {
	case "traffic":
		n := f.Int("seconds", 3, "采样秒数 1–10")
		idx := f.Int("interface", 0, "接口编号，0 自动选择")
		if e := parse(args); e != nil {
			return e
		}
		r, e := traffic.Run(ctx, *n, *idx)
		if e != nil {
			return e
		}
		return enc.Encode(r)
	case "cctv":
		target := f.String("target", "", "RTSP 地址，多路用换行分隔")
		n := f.Int("seconds", 3, "采样秒数 1–10")
		transport := f.String("transport", "auto", "auto/tcp/udp")
		remember := f.Bool("remember", false, "成功鉴权后保存凭据")
		if e := parse(args); e != nil {
			return e
		}
		s, e := storage.Open(filepath.Join(homeDir(), "history.db"))
		if e != nil {
			return e
		}
		defer s.Close()
		r, e := cctv.Audit(ctx, s, cctv.Request{Targets: strings.Fields(*target), Seconds: *n, Transport: *transport, Remember: *remember})
		if e == nil {
			e = handover.SaveCameras(ctx, s, r)
		}
		if e != nil {
			return e
		}
		return enc.Encode(r)
	case "perf":
		if len(args) == 0 {
			return errors.New("请选择 perf serve 或 perf test")
		}
		switch args[0] {
		case "serve":
			addr := f.String("listen", ":19520", "本端监听地址")
			if e := parse(args[1:]); e != nil {
				return e
			}
			s, e := perf.Listen(*addr)
			if e != nil {
				return e
			}
			defer s.Close()
			if e = enc.Encode(s.Ticket()); e != nil {
				return e
			}
			r, e := s.Serve(ctx)
			if e != nil {
				return e
			}
			return enc.Encode(r)
		case "test":
			target := f.String("target", "", "对端 host:port")
			token := f.String("token", os.Getenv("NETPULSE_PERF_TOKEN"), "本次会话口令，省略后从标准输入读取")
			secs := f.Int("seconds", 3, "秒数 1–30")
			udp := f.Bool("udp", false, "UDP 单向丢包与抖动")
			direction := f.String("direction", "both", "up/down/both")
			if e := parse(args[1:]); e != nil {
				return e
			}
			if *token == "" {
				fmt.Fprintln(errout, "请输入对端显示的一次性口令：")
				s := bufio.NewScanner(os.Stdin)
				if !s.Scan() {
					return errors.New("缺少会话口令")
				}
				*token = strings.TrimSpace(s.Text())
			}
			r, e := perf.Test(ctx, perf.Config{Target: *target, Seconds: *secs, UDP: *udp, Direction: *direction}, *token)
			if e != nil {
				return e
			}
			return enc.Encode(r)
		}
	}
	return errors.New("未知测速操作")
}
