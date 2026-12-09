package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/baseline"
	"netpulse/internal/storage"
	"netpulse/internal/toolbox"
	"os"
	"os/signal"
	"path/filepath"
)

func releaseCLI(cmd string, args []string, out, errout io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	enc := json.NewEncoder(out)
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	f.SetOutput(errout)
	if cmd == "baseline" {
		compare := f.Bool("compare", false, "只读对比已保存的基准")
		if e := f.Parse(args); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("多余参数")
		}
		s, e := storage.OpenReadOnly(filepath.Join(homeDir(), "history.db"))
		if errors.Is(e, os.ErrNotExist) {
			return enc.Encode(map[string]any{"saved": false})
		}
		if e != nil {
			return e
		}
		defer s.Close()
		var v baseline.Snapshot
		e = s.Document(ctx, "health", "current", &v)
		if errors.Is(e, sql.ErrNoRows) {
			return enc.Encode(map[string]any{"saved": false})
		}
		if e != nil {
			return e
		}
		if !*compare {
			return enc.Encode(v)
		}
		d, e := baseline.Verify(ctx, s)
		if e != nil {
			return e
		}
		return enc.Encode(d)
	}
	if len(args) == 0 {
		return errors.New("用法：toolbox ports | hosts | cidr <网段> [-bits N] | mac <地址>")
	}
	var v any
	var e error
	switch args[0] {
	case "ports", "hosts":
		if len(args) != 1 {
			return errors.New("多余参数")
		}
		if args[0] == "ports" {
			v, e = toolbox.LocalPorts(ctx)
		} else {
			v, e = toolbox.LocalHosts()
		}
	case "mac":
		if len(args) != 2 {
			return errors.New("需要一个 MAC")
		}
		v, e = toolbox.MAC(args[1])
	case "cidr":
		if len(args) < 2 {
			return errors.New("需要 CIDR")
		}
		bits := f.Int("bits", 0, "子前缀长度")
		if e = f.Parse(args[2:]); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("多余参数")
		}
		if f.NFlag() == 0 {
			bits = nil
		}
		v, e = toolbox.CIDR(args[1], bits)
	default:
		return errors.New("未知只读工具")
	}
	if e != nil {
		return e
	}
	return enc.Encode(v)
}
