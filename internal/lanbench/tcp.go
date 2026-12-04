// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"time"
)

func sendTCP(ctx context.Context, w wire, p frame, count *atomic.Uint64) error {
	start := time.Now()
	end := start.Add(time.Duration(p.Seconds) * time.Second)
	// Allow one bounded final write so the receiver can drain normally.
	_ = w.SetWriteDeadline(end.Add(time.Second))
	buffer := make([]byte, 64*1024)
	written := uint64(0)
	for time.Now().Before(end) && ctx.Err() == nil {
		if p.LimitMbps > 0 {
			bits := (written + uint64(len(buffer))) * 8 * uint64(p.Flows)
			// Valid phases run at most 30 seconds; the paced bit count fits in uint64 after scaling.
			due := start.Add(time.Duration(bits * 1000 / uint64(p.LimitMbps)))
			if due.After(end) {
				if err := wait(ctx, end); err != nil {
					return err
				}
				break
			}
			if err := wait(ctx, due); err != nil {
				return err
			}
		}
		n, err := w.Write(buffer)
		written += uint64(n)
		if count != nil {
			count.Add(uint64(n))
		}
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return w.CloseWrite()
}

func receiveTCP(w wire, count *atomic.Uint64) (uint64, error) {
	buffer := make([]byte, 64*1024)
	var received uint64
	for {
		n, err := w.reader.Read(buffer)
		received += uint64(n)
		if count != nil {
			count.Add(uint64(n))
		}
		if errors.Is(err, io.EOF) {
			return received, nil
		}
		if err != nil {
			return received, err
		}
	}
}

func dial(ctx context.Context, dest string, source net.IP) (wire, error) {
	d := net.Dialer{Timeout: handshake}
	if source != nil {
		d.LocalAddr = &net.TCPAddr{IP: source}
	}
	conn, err := d.DialContext(ctx, "tcp4", dest)
	if err != nil {
		return wire{}, err
	}
	w := newWire(conn.(*net.TCPConn))
	_ = w.SetDeadline(time.Now().Add(handshake))
	return w, nil
}
