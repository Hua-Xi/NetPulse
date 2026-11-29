package snmpaudit

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strconv"
	"time"
)

// Only these forwarding, interface identity and LLDP columns are used for asset tracing.
var bridgeRoots = map[string]bool{
	"1.3.6.1.2.1.17.4.3.1.2": true, "1.3.6.1.2.1.17.7.1.2.2.1.2": true,
	"1.3.6.1.2.1.17.1.4.1.2": true, "1.3.6.1.2.1.31.1.1.1.1": true, "1.3.6.1.2.1.2.2.1.2": true,
	"1.0.8802.1.1.2.1.3.7.1.3": true, "1.0.8802.1.1.2.1.3.7.1.4": true,
	"1.0.8802.1.1.2.1.4.1.1.9": true, "1.3.6.1.2.1.1.5": true,
}

func WalkColumns(parent context.Context, target string, key []byte, roots []string) (map[string]map[string]string, error) {
	return walkAllowedColumns(parent, target, key, roots, bridgeRoots)
}

// RFC 3805 input trays, marker supplies, and active alert codes only.
var printerRoots = map[string]bool{
	"1.3.6.1.2.1.43.8.2.1.10": true, "1.3.6.1.2.1.43.8.2.1.18": true,
	"1.3.6.1.2.1.43.11.1.1.5": true, "1.3.6.1.2.1.43.11.1.1.6": true,
	"1.3.6.1.2.1.43.11.1.1.8": true, "1.3.6.1.2.1.43.11.1.1.9": true,
	"1.3.6.1.2.1.43.18.1.1.7": true,
}

func WalkPrinterColumns(ctx context.Context, target string, key []byte, roots []string) (map[string]map[string]string, error) {
	return walkAllowedColumns(ctx, target, key, roots, printerRoots)
}
func walkAllowedColumns(parent context.Context, target string, key []byte, roots []string, allowed map[string]bool) (map[string]map[string]string, error) {
	ip, err := address(target)
	if err != nil {
		return nil, err
	}
	if len(key) == 0 || len(key) > 128 || bytes.ContainsAny(key, "\x00\r\n") {
		return nil, errors.New("只读团体名无效")
	}
	if len(roots) == 0 || len(roots) > len(allowed) {
		return nil, errors.New("读取的表数量超出范围")
	}
	for _, root := range roots {
		if !allowed[root] {
			return nil, errors.New("当前检查不读取这张表")
		}
	}
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	var dial net.Dialer
	conn, err := dial.DialContext(ctx, "udp", net.JoinHostPort(ip, "161"))
	if err != nil {
		return nil, errors.New("无法连接设备管理地址")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	c := client{conn, key, nextID()}
	cols := make(map[string]map[string]string, len(roots))
	for _, root := range roots {
		rows, err := c.walk(ctx, root)
		if err != nil {
			return nil, err
		}
		values := make(map[string]string, len(rows))
		for k, v := range rows {
			if n, ok := v.signed(); ok {
				values[k] = strconv.FormatInt(n, 10)
			} else if n, ok := v.number(); ok {
				values[k] = strconv.FormatUint(n, 10)
			} else if v.tag == 4 {
				values[k] = v.text()
			}
		}
		cols[root] = values
	}
	return cols, nil
}
