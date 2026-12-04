package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"netpulse.mobile/internal/api"
	"netpulse.mobile/internal/rootprobe"
	"netpulse.mobile/internal/site"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func run() error {
	dir := flag.String("data-dir", ".", "现场数据目录")
	watch := flag.Bool("watch-stdin", false, "父进程关闭输入管道时退出")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *watch {
		go func() { _, _ = io.Copy(io.Discard, os.Stdin); cancel() }()
	}
	st, e := site.Open(*dir)
	if e != nil {
		return e
	}
	var raw [24]byte
	if _, e = rand.Read(raw[:]); e != nil {
		return e
	}
	token := hex.EncodeToString(raw[:])
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	handler := api.New(l.Addr().String(), token, st)
	defer handler.Close()
	srv := http.Server{Handler: handler, BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	if e = json.NewEncoder(os.Stdout).Encode(map[string]any{"port": l.Addr().(*net.TCPAddr).Port, "token": token}); e != nil {
		srv.Close()
		return e
	}
	select {
	case <-ctx.Done():
		stop, end := context.WithTimeout(context.Background(), 15*time.Second)
		defer end()
		if e = srv.Shutdown(stop); e != nil {
			_ = srv.Close()
		}
		e = <-done
	case e = <-done:
	}
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
func Main() {
	entry := run
	if len(os.Args) == 2 && os.Args[1] == "-root-helper" {
		// A closed parent pipe must let the helper return through alias cleanup,
		// including when it closes during a captured response.
		signal.Ignore(syscall.SIGPIPE)
		entry = func() error { return rootprobe.Serve(os.Stdin, os.Stdout) }
	}
	if e := entry(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
