package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/handover"
	"netpulse/internal/l2radar"
	"netpulse/internal/snmpaudit"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
)

func auditCLI(cmd string, args []string, out, stderr io.Writer) error {
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(stderr)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if cmd == "radar" {
		idx := f.Int("interface", 0, "本机接口编号")
		seconds := f.Int("seconds", 5, "监听 1–30 秒")
		dhcp := f.Bool("dhcp", false, "发送一次 DHCP Discover")
		if e := f.Parse(args); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("多余参数")
		}
		v, e := l2radar.Run(ctx, *idx, *seconds, *dhcp)
		if e != nil {
			return e
		}
		return enc.Encode(v)
	}
	ip := f.String("target", "", "单个交换机管理 IP")
	key := f.String("community", "", "只读团体名，省略时优先从当前现场凭据库读取")
	if e := f.Parse(args); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return errors.New("多余参数")
	}
	s, e := storage.Open(filepath.Join(homeDir(), "history.db"))
	if e != nil {
		return e
	}
	defer s.Close()
	r, e := snmpaudit.Run(ctx, s, *ip, *key)
	if e == nil {
		e = handover.SaveSNMP(ctx, s, r)
	}
	if e != nil {
		return e
	}
	return enc.Encode(r)
}
