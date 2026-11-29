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
	ip, err := address(target)
	if err != nil {
		return nil, err
	}
	if len(key) == 0 || len(key) > 128 || bytes.ContainsAny(key, "\x00\r\n") {
		return nil, errors.New("只读团体名无效")
	}
	if len(roots) == 0 || len(roots) > len(bridgeRoots) {
		return nil, errors.New("请选择设备的转发表或邻居表")
	}
	for _, root := range roots {
		if !bridgeRoots[root] {
			return nil, errors.New("此表不在端口溯源范围内")
		}
	}
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	var dial net.Dialer
	conn, err := dial.DialContext(ctx, "udp", net.JoinHostPort(ip, "161"))
	if err != nil {
		return nil, errors.New("无法连接交换机管理地址")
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
			if n, ok := v.number(); ok {
				values[k] = strconv.FormatUint(n, 10)
			} else if v.tag == 4 {
				values[k] = v.text()
			}
		}
		cols[root] = values
	}
	return cols, nil
}
