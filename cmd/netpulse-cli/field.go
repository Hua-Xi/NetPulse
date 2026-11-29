package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/discovery"
	"netpulse/internal/inventory"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
)

func fieldCLI(cmd string, args []string, out, errout io.Writer) error {
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(errout)
	enc := json.NewEncoder(out)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	parse := func() error {
		if e := f.Parse(args); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("存在多余参数")
		}
		return nil
	}
	if cmd == "discover" {
		var c discovery.Config
		f.IntVar(&c.Index, "interface", 0, "网卡索引，使用 -list 查看")
		f.IntVar(&c.Rounds, "rounds", 3, "扫描轮数 1–5")
		f.IntVar(&c.Seconds, "seconds", 3, "发现窗口 1–10 秒")
		f.BoolVar(&c.Passive, "passive", false, "附加 Npcap 链路元数据监听")
		list := f.Bool("list", false, "列出可用网卡")
		if e := parse(); e != nil {
			if e == flag.ErrHelp {
				return nil
			}
			return e
		}
		if *list || c.Index == 0 {
			ads, e := discovery.Adapters()
			if e != nil {
				return e
			}
			return enc.Encode(ads)
		}
		db, e := storage.Open(filepath.Join(homeDir(), "history.db"))
		if e != nil {
			return e
		}
		defer db.Close()
		var v discovery.Result
		_, e = discovery.Rounds(ctx, c, func(r discovery.Result) error { var err error; v, err = db.SaveDiscovery(ctx, r); return err })
		if e != nil {
			return e
		}
		return enc.Encode(v)
	}
	mode := f.String("view", "assets", "assets、diff 或 logs")
	before := f.String("before", "trusted", "可信基线 trusted，自动比较 auto，或历史 ID")
	after := f.String("after", "", "扫描 ID，空值查看最新")
	if e := parse(); e != nil {
		if e == flag.ErrHelp {
			return nil
		}
		return e
	}
	if *mode != "assets" && *mode != "diff" && *mode != "logs" {
		return errors.New("未知台账视图")
	}
	db, e := storage.OpenReadOnly(filepath.Join(homeDir(), "history.db"))
	if errors.Is(e, os.ErrNotExist) {
		if *mode == "diff" {
			return enc.Encode(inventory.Diff{Changes: []inventory.Change{}})
		}
		return enc.Encode([]any{})
	}
	if e != nil {
		return e
	}
	defer db.Close()
	var v any
	switch *mode {
	case "assets":
		v, e = db.Assets(ctx)
	case "logs":
		v, e = db.InspectionLogs(ctx)
	case "diff":
		if *before == "auto" {
			*before = ""
		}
		v, e = db.Compare(ctx, *before, *after)
	}
	if e != nil {
		return e
	}
	return enc.Encode(v)
}
