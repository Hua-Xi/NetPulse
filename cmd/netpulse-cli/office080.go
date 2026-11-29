package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"netpulse/internal/mystery"
	"netpulse/internal/printer"
	"netpulse/internal/sitechecks"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
)

func officeCLI(cmd string, args []string, out, errout io.Writer) error {
	sub := map[string]string{"printer": "audit", "mystery": "check", "inventory": "timeline"}[cmd]
	f := flag.NewFlagSet(cmd+" "+sub, flag.ContinueOnError)
	f.SetOutput(errout)
	var pr printer.Request
	var mr mystery.Request
	limit, offset := 12, 0
	switch cmd {
	case "printer":
		f.StringVar(&pr.Role, "role", "client", "host 共享主机 / client 客户端 / direct 网口直连")
		f.StringVar(&pr.Target, "target", "", "网口打印机的 IP（直连模式）")
		f.StringVar(&pr.Queue, "queue", "", "本机队列名")
		f.StringVar(&pr.Code, "code", "", "完整的打印错误码")
	case "mystery":
		f.StringVar(&mr.Mode, "mode", "all", "all / smb / ipv6 / power / ncsi")
		f.StringVar(&mr.Target, "target", "", "共享主机或要对比双栈的域名")
		f.StringVar(&mr.ErrorCode, "code", "", "已见到的共享错误码，如 1219")
	case "inventory":
		f.IntVar(&limit, "limit", 12, "本页扫描次数（1–50）")
		f.IntVar(&offset, "offset", 0, "跳过最近的扫描次数")
	}
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		f.Usage()
		return nil
	}
	if len(args) == 0 || args[0] != sub {
		return fmt.Errorf("请使用 netpulse-cli %s %s -h 查看用法", cmd, sub)
	}
	if e := f.Parse(args[1:]); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return nil
		}
		return e
	}
	if f.NArg() != 0 {
		return errors.New("存在多余参数")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	enc := json.NewEncoder(out)
	if cmd == "mystery" {
		v, e := mystery.Check(ctx, mr)
		if e != nil {
			return e
		}
		return enc.Encode(v)
	}
	var db *storage.Store
	if cmd == "inventory" || pr.Role == "direct" {
		d, e := storage.OpenReadOnly(filepath.Join(homeDir(), "history.db"))
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if e == nil {
			db = d
			defer db.Close()
		}
	}
	if cmd == "inventory" {
		v, e := db.Timeline(ctx, limit, offset)
		if e != nil {
			return e
		}
		return enc.Encode(v)
	}
	v, e := sitechecks.Printer(ctx, db, pr)
	if e != nil {
		return e
	}
	return enc.Encode(v)
}
