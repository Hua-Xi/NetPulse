package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/playbook"
	"netpulse/internal/sitechecks"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
)

func playbookCLI(args []string, out, errout io.Writer) error {
	if len(args) == 0 {
		return errors.New("用法：playbook list 或 playbook run -name 剧本名 -target 设备IP -interface 网卡编号")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	db, e := storage.Open(filepath.Join(homeDir(), "history.db"))
	if e != nil {
		return e
	}
	defer db.Close()
	bs, e := playbook.List(ctx, db)
	if e != nil {
		return e
	}
	if args[0] == "list" {
		return json.NewEncoder(out).Encode(bs)
	}
	if args[0] != "run" {
		return errors.New("支持 list 和 run")
	}
	f := flag.NewFlagSet("playbook run", flag.ContinueOnError)
	f.SetOutput(errout)
	name := f.String("name", "", "剧本名称")
	ip := f.String("target", "", "设备 IP")
	idx := f.Int("interface", 0, "网卡编号")
	if e = f.Parse(args[1:]); e != nil {
		return e
	}
	for _, b := range bs {
		if b.Name == *name {
			r, e := sitechecks.Execute(ctx, db, b, *ip, *idx, nil)
			if ee := json.NewEncoder(out).Encode(r); ee != nil {
				return ee
			}
			return e
		}
	}
	return errors.New("没有找到这个剧本")
}
