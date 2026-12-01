package snmpaudit

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"time"
)

// Reject overlapping cycles rather than queueing another outage after a double tap.
var cycling sync.Map

func validIndex(s string) bool {
	n, err := strconv.ParseUint(s, 10, 31)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == s
}

type powerControl struct {
	peer    string
	key     []byte
	version int
	oid     string
	timeout time.Duration
}

// A new connected UDP socket for each exchange prevents a late acknowledgement
// from an earlier SET from being mistaken for a fresh read-back.
func (p powerControl) exchange(ctx context.Context, want int) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", p.peer)
	if err != nil {
		return 0, errors.New("无法连接交换机管理地址")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline := time.Now().Add(p.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err = conn.SetDeadline(deadline); err != nil {
		return 0, err
	}
	tag, val := byte(0xa0), tlv(5, nil)
	if want == 1 || want == 2 {
		tag, val = 0xa3, integer(want)
	} else if want != 0 {
		return 0, invalid
	}
	id := nextID()
	if _, err = conn.Write(envelope(p.version, tag, id, p.key, 0, p.oid, val)); err != nil {
		return 0, errors.New("PoE 端口请求发送失败")
	}
	buf := make([]byte, 2048)
	n, err := conn.Read(buf)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("PoE 端口未应答，请核对凭据和写权限")
	}
	values, err := response(buf[:n], p.key, id, p.version)
	if err != nil {
		return 0, err
	}
	if len(values) != 1 || values[0].name != p.oid {
		return 0, invalid
	}
	n64, ok := values[0].value.signed()
	if !ok || (n64 != 1 && n64 != 2) || want != 0 && int(n64) != want {
		return 0, errors.New("设备未确认所选 PoE 端口的管理状态")
	}
	return int(n64), nil
}

// Cycle is called after the application validates a one-use operator confirmation
// bound to target, group and port. Only the RFC 3621 admin-enable object is written.
func Cycle(ctx context.Context, target, community, group, port string, versions ...string) error {
	ip, err := address(target)
	if err != nil {
		return err
	}
	v, err := protocol(versions)
	if err != nil {
		return err
	}
	if err = checkCommunity(community); err != nil {
		return err
	}
	if !validIndex(group) || !validIndex(port) {
		return errors.New("请选择设备回报的 PSE 组号和端口号")
	}
	key := []byte(community)
	defer clear(key)
	p := powerControl{peer: net.JoinHostPort(ip, "161"), key: key, version: v, oid: pse + "3." + group + "." + port, timeout: 1200 * time.Millisecond}
	return cycleAt(ctx, p, 3*time.Second)
}

func cycleAt(ctx context.Context, p powerControl, offTime time.Duration) error {
	if _, busy := cycling.LoadOrStore(p.peer, true); busy {
		return errors.New("该交换机已有供电操作正在进行")
	}
	defer cycling.Delete(p.peer)
	initial, err := p.exchange(ctx, 0)
	if err != nil {
		return err
	}
	if initial != 1 {
		return errors.New("端口原本未启用供电，未执行重启")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// Once this SET may have left the device, even an absent reply or a
	// canceled HTTP request has to lead to a separate restoration attempt.
	_, offErr := p.exchange(ctx, 2)
	if offErr == nil {
		got, readErr := p.exchange(ctx, 0)
		switch {
		case readErr != nil:
			offErr = readErr
		case got != 2:
			offErr = errors.New("未核实端口断电")
		default:
			timer := time.NewTimer(offTime)
			select {
			case <-timer.C:
			case <-ctx.Done():
				offErr = ctx.Err()
			}
			timer.Stop()
		}
	}
	// The read-back, rather than a SET acknowledgement, confirms restoration.
	recoverCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*p.timeout)
	defer cancel()
	for i := 0; i < 3; i++ {
		_, _ = p.exchange(recoverCtx, 1)
		current, readErr := p.exchange(recoverCtx, 0)
		if readErr == nil && current == 1 {
			if errors.Is(offErr, denied) {
				return errors.New("设备拒绝写入，请核对 PoE 写权限。已复核端口恢复启用供电")
			}
			if offErr != nil {
				return errors.New("重启过程未完整确认，已复核端口恢复启用供电")
			}
			return nil
		}
	}
	return errors.New("未能确认 PoE 端口恢复供电，请立即在交换机上核对该端口")
}
