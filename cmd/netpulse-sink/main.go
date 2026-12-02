// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"

	"netpulse/internal/sessionbench"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	cancel()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	var cfg sessionbench.SinkConfig
	flags := flag.NewFlagSet("netpulse-sink", flag.ContinueOnError)
	// Some flag errors echo the supplied value. Only print our own error text.
	flags.SetOutput(io.Discard)
	flags.StringVar(&cfg.Listen, "listen", "127.0.0.1", "本机监听 IP 地址")
	flags.IntVar(&cfg.BasePort, "base-port", 19100, "第一个 TCP 端口")
	flags.IntVar(&cfg.Ports, "ports", 8, "连续监听端口数（1 至 16）")
	flags.StringVar(&cfg.Token, "token", "", "双方预先约定的口令，也可通过环境变量 NETPULSE_SINK_TOKEN 提供")
	readCounts := flags.Bool("read-conntrack", false, "读取本机 Linux conntrack 计数并退出")
	flags.IntVar(&cfg.MaxConns, "max-conns", 16, "同时处理的握手数上限")
	flags.Usage = func() {
		fmt.Fprintln(out, "用法：netpulse-sink [参数]")
		fmt.Fprintln(out, "NetPulse 低频 TCP 配对诊断接收端")
		flags.SetOutput(out)
		flags.PrintDefaults()
		flags.SetOutput(io.Discard)
	}

	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "参数格式有误，请运行 netpulse-sink -h 查看用法")
		return 2
	}

	if *readCounts {
		if err := printConntrack(out, runtime.GOOS, os.DirFS("/proc/sys/net/netfilter")); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		return 0
	}
	if cfg.Token == "" {
		cfg.Token = os.Getenv("NETPULSE_SINK_TOKEN")
	}
	if cfg.Token == "" {
		fmt.Fprintln(errOut, "请使用 -token 或环境变量 NETPULSE_SINK_TOKEN 设置共享口令")
		return 2
	}
	if cfg.MaxConns < 1 || cfg.MaxConns > 20000 {
		fmt.Fprintln(errOut, "-max-conns 的范围为 1 至 20000")
		return 2
	}

	var manager sessionbench.Manager
	status, err := manager.StartSink(cfg)
	if err != nil {
		fmt.Fprintln(errOut, "启动失败：", err)
		return 1
	}
	defer manager.Close()
	fmt.Fprintln(out, fileLimit())
	first := net.JoinHostPort(cfg.Listen, strconv.Itoa(status.BasePort))
	fmt.Fprintf(out, "接收端已就绪：%s 起，共 %d 个连续 TCP 端口，实际同时握手上限 %d。按 Ctrl+C 停止。\n", first, status.Ports, status.MaxConns)
	<-ctx.Done()
	return 0
}
