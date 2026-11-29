package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/blamesplit"
	"netpulse/internal/datadir"
	"netpulse/internal/ipam"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
)

func siteCLI(cmd string, args []string, w, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(stderr)
	op := ""
	if cmd == "project" {
		if len(args) == 0 {
			return errors.New("project list | create -name 名称 | export -id 编号 -file 文件 | import -file 文件")
		}
		op, args = args[0], args[1:]
	}
	base := f.String("data-dir", datadir.Current().Path, "数据根目录")
	id := f.String("id", "", "现场编号（默认当前现场）")
	file := f.String("file", "", "交接包路径")
	name := f.String("name", "", "名称")
	note := f.String("note", "", "现场备注")
	cidr := f.String("cidr", "", "IPv4 /24")
	target := f.String("target", "", "单目标 IP、主机或 URL")
	if e := f.Parse(args); e != nil {
		return e
	}
	left := f.Args()
	if len(left) > 1 {
		return errors.New("参数过多")
	}
	if len(left) == 1 {
		switch op {
		case "create":
			*name = left[0]
		case "export", "import":
			*file = left[0]
		default:
			return errors.New("无效参数")
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if cmd == "blame" {
		r, e := blamesplit.Run(ctx, *target)
		if e != nil {
			return e
		}
		return enc.Encode(r)
	}
	c, e := storage.Open(filepath.Join(*base, "history.db"))
	if e != nil {
		return e
	}
	defer c.Close()
	if *id == "" {
		*id = storage.ActiveID(*base)
	}
	switch op {
	case "list":
		p, e := c.Projects(ctx)
		if e != nil {
			return e
		}
		return enc.Encode(p)
	case "create":
		p, e := c.CreateProject(ctx, *base, *name, *note, nil)
		if e != nil {
			return e
		}
		return enc.Encode(p)
	case "import":
		r, e := os.Open(*file)
		if e != nil {
			return e
		}
		defer r.Close()
		p, e := projectio.Import(ctx, c, *base, r)
		if e != nil {
			return e
		}
		return enc.Encode(p)
	}
	p, e := c.Project(ctx, *id)
	if e != nil {
		return e
	}
	d, _ := storage.SiteDirectory(*base, p.ID)
	s := c
	if p.ID != "default" {
		s, e = storage.Open(filepath.Join(d, "history.db"))
		if e != nil {
			return e
		}
		defer s.Close()
	}
	if cmd == "ipam" {
		m, e := ipam.Read(ctx, s, *cidr)
		if e != nil {
			return e
		}
		return enc.Encode(m)
	}
	if op == "export" {
		b, e := projectio.Export(ctx, s, p)
		if e != nil {
			return e
		}
		if e = projectio.CheckVault(ctx, c, b); e != nil {
			return e
		}
		if *file == "" {
			_, e = w.Write(b)
			return e
		}
		return projectio.Write(*file, b)
	}
	return errors.New("未知现场操作")
}
