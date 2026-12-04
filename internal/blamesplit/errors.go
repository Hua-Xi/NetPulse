package blamesplit

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
)

func diagnosticError(err error, connected bool) string {
	var dns *net.DNSError
	var network net.Error
	var certificate *tls.CertificateVerificationError
	var tlsRecord tls.RecordHeaderError
	switch {
	case errors.Is(err, context.Canceled):
		return "诊断已停止"
	case errors.As(err, &dns):
		if dns.IsTimeout {
			return "域名解析超时，请检查本机 DNS 与网络"
		}
		if dns.IsNotFound {
			return "找不到目标域名，请检查拼写或 DNS 记录"
		}
		return "域名解析失败，请检查本机 DNS 与网络"
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.Errno(10061)):
		return "目标设备拒绝连接（端口未开放或服务未启动）"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, syscall.ETIMEDOUT), errors.Is(err, syscall.Errno(10060)),
		errors.As(err, &network) && network.Timeout():
		if connected {
			return "连接已建立，等待握手或服务响应超时"
		}
		return "连接目标超时，请检查地址、链路或防火墙"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH),
		errors.Is(err, syscall.Errno(10051)), errors.Is(err, syscall.Errno(10065)):
		return "目标网络不可达，请检查网关与路由"
	case errors.Is(err, syscall.EADDRNOTAVAIL), errors.Is(err, syscall.Errno(10049)):
		return "本机网卡地址已不可用，请刷新网卡后重试"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.Errno(10054)), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "连接中途断开，请检查链路和目标服务"
	case errors.As(err, &certificate):
		return "目标 TLS 证书校验失败，请核对系统时间、域名和证书"
	case errors.As(err, &tlsRecord):
		return "目标端口未完成 TLS 握手，请核对 HTTP / HTTPS 和端口"
	case connected && strings.Contains(strings.ToLower(err.Error()), "tls"):
		return "TLS 握手失败，请核对协议、证书与服务端配置"
	case connected:
		return "已建立连接，但未收到完整服务响应"
	default:
		return "连接目标失败，请检查地址、端口与链路"
	}
}
