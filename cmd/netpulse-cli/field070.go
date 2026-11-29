package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"netpulse/internal/datadir"
	"netpulse/internal/firewall"
	"netpulse/internal/handover"
	"netpulse/internal/storage"
	"netpulse/internal/wifi"
)

func release070CLI(command string, args []string, out, errout io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(errout)
	switch command {
	case "wifi":
		f.Usage = func() { fmt.Fprintln(errout, "用法：netpulse-cli wifi scan") }
		if len(args) == 1 && args[0] == "scan" {
			ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			r, err := wifi.Scan(ctx)
			if err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(r)
		}
		if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
			f.Usage()
			return nil
		}
		return errors.New("用法：netpulse-cli wifi scan")
	case "firewall":
		proto := f.String("protocol", "", "TCP 或 UDP，指定端口时默认 TCP")
		port := f.Int("port", 0, "本地监听端口，留空只看配置文件")
		if err := f.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if f.NArg() != 0 {
			return errors.New("请用 -protocol 和 -port 指定查询条件")
		}
		if *proto == "" && *port != 0 {
			*proto = "TCP"
		}
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		r, err := firewall.Check(ctx, *proto, *port)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(r)
	case "handover":
		path := f.String("out", "handover.zip", "交付包保存位置")
		cidr := f.String("cidr", "", "分配表使用的 IPv4 /24 网段，可从现场记录选择")
		if err := f.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if f.NArg() != 0 || *path == "" {
			return errors.New("用法：handover -out handover.zip [-cidr 网段/24]")
		}
		if filepath.Ext(*path) != ".zip" {
			return errors.New("交付包请使用 .zip 后缀")
		}
		root := datadir.Current().Path
		id := storage.ActiveID(root)
		cat, err := storage.Open(filepath.Join(root, "history.db"))
		if err != nil {
			return err
		}
		defer cat.Close()
		project, err := cat.Project(ctx, id)
		if err != nil {
			return err
		}
		db := cat
		if id != "default" {
			dir, err := storage.SiteDirectory(root, id)
			if err != nil {
				return err
			}
			db, err = storage.Open(filepath.Join(dir, "history.db"))
			if err != nil {
				return err
			}
			defer db.Close()
		}
		if err = handover.Archive(ctx, db, project.Name, *cidr, *path, cat); err != nil {
			return err
		}
		fmt.Fprintln(out, *path)
		return nil
	}
	return errors.New("未知子命令")
}
