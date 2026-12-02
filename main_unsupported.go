//go:build !windows && !bindings

package main

import "fmt"

func main() {
	fmt.Println("NetPulse 桌面程序面向 Windows；其他平台可使用 cmd/netpulse-cli 的 TCP/HTTP/UDP/DNS 与离线单测。")
}
