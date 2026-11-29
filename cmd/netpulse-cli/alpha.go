package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"time"

	"netpulse/internal/monitor"
	"netpulse/internal/netcard"
)

func readOnlyAlpha(command string, args []string, out, errout io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(errout)
	encode := json.NewEncoder(out)
	encode.SetIndent("", "  ")
	if command == "netcard" {
		if err := f.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if f.NArg() != 0 {
			return errors.New("用法：netpulse-cli netcard")
		}
		inv, err := (netcard.WindowsExecutor{}).Inspect(ctx)
		if err != nil {
			return err
		}
		return encode.Encode(inv)
	}
	target := f.String("target", "127.0.0.1", "目标单播 IP")
	path := f.String("csv", "", "本地 CSV 或制表符文件，最多 24 个目标")
	duration := f.Int("seconds", 5, "运行 2–60 秒")
	burst := f.Int("burst", 1, "每轮突发 1–8 包")
	payload := f.Int("size", 1400, "ICMP 载荷 1–1400 字节")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *duration < 2 || *duration > 60 {
		return errors.New("运行时间须为 2–60 秒，请使用具名参数")
	}
	w := monitor.Workspace{Name: "CLI 短时监控", Payload: *payload, Burst: *burst, Targets: []monitor.Target{{IP: *target}}}
	if *path != "" {
		file, err := os.Open(*path)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(file, 96*1024+1))
		file.Close()
		if err != nil {
			return err
		}
		w.Targets, err = monitor.Parse(string(data))
		if err != nil {
			return err
		}
	}
	r := monitor.New(ctx, "", nil)
	defer r.Close()
	if err := r.Start(w); err != nil {
		return err
	}
	timer := time.NewTimer(time.Duration(*duration) * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
	r.Stop()
	return encode.Encode(r.View(0))
}
