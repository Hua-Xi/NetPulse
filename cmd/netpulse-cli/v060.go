package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"netpulse/internal/autoheal"
	"netpulse/internal/fiber"
	"netpulse/internal/netcard"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
)

func field060(cmd string, args []string, out, errout io.Writer) error {
	if len(args) == 0 {
		return errors.New("用法：heal check [-interface 索引]；fiber calc -spec 规格 -rx dBm / fiber otdr -file 曲线.sor / fiber specs")
	}
	sub := args[0]
	args = args[1:]
	f := flag.NewFlagSet(cmd+" "+sub, flag.ContinueOnError)
	f.SetOutput(errout)
	parse := func() error {
		if e := f.Parse(args); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("多余的命令参数")
		}
		return nil
	}
	enc := json.NewEncoder(out)
	if cmd == "heal" && sub == "check" {
		index := f.Int("interface", 0, "网卡索引；0 自动选择")
		if err := parse(); err != nil {
			return err
		}
		if *index < 0 {
			return errors.New("网卡索引不能为负数")
		}
		db, err := storage.Open(filepath.Join(homeDir(), "history.db"))
		if err != nil {
			return err
		}
		defer db.Close()
		svc := &netcard.Service{Exec: netcard.WindowsExecutor{}, Store: db}
		defer svc.Close()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		r, err := autoheal.New(svc).Check(ctx, *index)
		if err != nil {
			return err
		}
		return enc.Encode(r)
	}
	if cmd != "fiber" {
		return errors.New("命令行自愈入口仅支持 heal check")
	}
	switch sub {
	case "specs":
		if err := parse(); err != nil {
			return err
		}
		return enc.Encode(fiber.Specs())
	case "calc":
		in := fiber.PowerInput{}
		f.StringVar(&in.SpecID, "spec", "", "模块规格 ID，使用 fiber specs 查看")
		f.Float64Var(&in.RxDBm, "rx", 0, "实测收光 dBm（必填）")
		tx := f.Float64("tx", 0, "发光 dBm，可选")
		km := f.Float64("km", 0, "长度 km，可选")
		f.IntVar(&in.Connectors, "connectors", 0, "连接器对数")
		f.IntVar(&in.Splices, "splices", 0, "熔接点数")
		if err := parse(); err != nil {
			return err
		}
		rx := false
		f.Visit(func(k *flag.Flag) {
			switch k.Name {
			case "rx":
				rx = true
			case "tx":
				in.TxDBm = tx
			case "km":
				in.LengthKM = km
			}
		})
		if !rx {
			return errors.New("请用 -rx 指定实测收光值")
		}
		r, err := fiber.Calculate(in)
		if err != nil {
			return err
		}
		return enc.Encode(r)
	case "otdr":
		path := f.String("file", "", "本地 SOR 文件")
		summary := f.Bool("summary", false, "只输出仪表参数与全部事件，省略采样点和操作员信息")
		if err := parse(); err != nil {
			return err
		}
		file, err := os.Open(*path)
		if err != nil {
			return err
		}
		defer file.Close()
		st, err := file.Stat()
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Size() > 16<<20 {
			return errors.New("请选择不超过 16 MiB 的普通 SOR 文件")
		}
		r, err := fiber.ParseSOR(file)
		if err != nil {
			return err
		}
		if *summary {
			return enc.Encode(r.Summary())
		}
		return enc.Encode(r)
	}
	return errors.New("光纤工具支持 specs、calc 和 otdr")
}
