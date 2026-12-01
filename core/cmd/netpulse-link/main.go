// netpulse-link connects an existing desktop NetPulse workspace to the mobile app via a shared inbox.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"time"

	"netpulse.mobile/internal/lanlink"
)

func main() {
	address := flag.String("bind", "", "电脑局域网地址及前缀，例如 192.168.1.10/24")
	dir := flag.String("dir", "netpulse-link", "文档收发目录")
	flag.Parse()
	source, err := netip.ParsePrefix(*address)
	if err != nil || !source.Addr().Is4() || !source.Addr().IsPrivate() || source.Bits() < 16 || source.Bits() > 30 {
		log.Fatal("请填写本机私网 IPv4 地址与前缀，例如 -bind 192.168.1.10/24")
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(source.Addr().String(), "0"))
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	receiver, err := lanlink.New(listener.Addr().String(), *dir, source)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("联动地址 http://%s\n配对码 %s（15 分钟有效）\n收发目录 %s\n", listener.Addr(), receiver.Code(), *dir)
	server := &http.Server{Handler: receiver, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	timer := time.AfterFunc(15*time.Minute, func() { _ = server.Shutdown(context.Background()) })
	defer timer.Stop()
	if err = server.Serve(listener); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
