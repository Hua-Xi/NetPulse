package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"netpulse/internal/blackbox"
	"netpulse/internal/fieldserv"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

func onsiteCLI(name string, args []string, out, errout io.Writer) error {
	if len(args) == 0 {
		return errors.New("请选择 serve syslog|tftp|http|ntp|arp 或 blackbox status|events")
	}
	action := args[0]
	f := flag.NewFlagSet(name+" "+action, flag.ContinueOnError)
	f.SetOutput(errout)
	enc := json.NewEncoder(out)
	if name == "serve" {
		if action != "syslog" && action != "tftp" && action != "http" && action != "ntp" && action != "arp" {
			return errors.New("请选择 syslog、tftp、http、ntp 或 arp")
		}
		addr := f.String("listen", "", "默认回环；局域网共享时指定本机网卡 IP:端口")
		code := f.String("code", "", "HTTP 自定义短路径，留空随机生成四位短码")
		single := f.Bool("single-client", false, "HTTP 链接只允许首位浏览器领取")
		idx := f.Int("interface", 0, "网关哨兵监听网卡编号")
		compare := f.Bool("dns", false, "网关异常时附加 DNS 对照")
		dir := f.String("root", "", "TFTP/HTTP 必填，只读共享目录")
		if e := f.Parse(args[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("存在多余参数")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		s, e := fieldserv.Start(ctx, fieldserv.Config{Kind: action, Listen: *addr, Root: *dir, SingleClient: *single, Code: *code, Interface: *idx, CompareDNS: *compare})
		if e != nil {
			return e
		}
		defer s.Close()
		fmt.Fprintln(errout, "已手动启动。Ctrl+C 停止；TFTP 可供监听接口可达的客户端读取指定目录。")
		if e = enc.Encode(s.State()); e != nil {
			return e
		}
		var seen uint64
		tick := time.NewTicker(400 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-s.Done():
				return nil
			case <-tick.C:
				v := s.State()
				for _, row := range v.Logs {
					if row.Sequence > seen {
						if e = enc.Encode(row); e != nil {
							return e
						}
						seen = row.Sequence
					}
				}
			}
		}
	}
	if action != "status" && action != "events" {
		return errors.New("请选择 status 或 events")
	}
	hours := f.Int("hours", 24, "24 或 168 小时")
	if e := f.Parse(args[1:]); e != nil {
		return e
	}
	if f.NArg() != 0 || (*hours != 24 && *hours != 168) {
		return errors.New("时间范围须为 24 或 168 小时")
	}
	dir := homeDir()
	if _, e := os.Stat(filepath.Join(dir, "blackbox.db")); os.IsNotExist(e) {
		if action == "events" {
			return enc.Encode([]blackbox.Event{})
		}
		return enc.Encode(blackbox.Status{Mode: "stopped"})
	}
	r, e := blackbox.Open(dir, true)
	if e != nil {
		return e
	}
	defer r.Close()
	if action == "events" {
		v, e := r.Events(*hours)
		if e != nil {
			return e
		}
		return enc.Encode(v)
	}
	v, e := r.Status()
	if e != nil {
		return e
	}
	return enc.Encode(v)
}
