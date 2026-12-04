// SPDX-License-Identifier: GPL-3.0-only
package rootprobe

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestPatch162SuFallback(t *testing.T) {
	first, second := "/system/xbin/su", "/su/bin/su"
	var attempts []string
	helper := &process{}
	got, err := connectSU(context.Background(), []string{first, second}, "/data/app/netpulse", func(_ context.Context, path string, args ...string) (*process, error) {
		attempts = append(attempts, path+" "+strings.Join(args[:len(args)-1], " "))
		if args[len(args)-1] != "exec '/data/app/netpulse' -root-helper" {
			t.Fatal(args)
		}
		if path == first {
			return nil, &os.PathError{Op: "fork/exec", Path: path, Err: syscall.ENOEXEC}
		}
		if args[0] == "-c" {
			return nil, errors.New("不支持 -c")
		}
		return helper, nil
	})
	want := []string{first + " -c", second + " -c", second + " 0 sh -c"}
	if err != nil || got != helper || !reflect.DeepEqual(attempts, want) {
		t.Fatalf("got %v, %v", attempts, err)
	}
	_, err = connectSU(context.Background(), []string{first, second}, "/data/app/netpulse", func(_ context.Context, path string, args ...string) (*process, error) {
		if path == first {
			return nil, syscall.ENOEXEC
		}
		return nil, errors.New("su 拒绝")
	})
	if err == nil || !strings.Contains(err.Error(), first) || !strings.Contains(err.Error(), second) || !strings.Contains(err.Error(), "exec format error") {
		t.Fatal(err)
	}
}

func TestPatch162Aliases(t *testing.T) {
	nics := []aliasInterface{{name: "eth0", index: 2, addrs: []netip.Addr{netip.MustParseAddr("192.168.8.240"), netip.MustParseAddr("10.1.1.2")}}}
	var adds, dels int
	s := aliasSession{snapshot: func() ([]aliasInterface, error) { return nics, nil }, change: func(index int, p netip.Prefix, add bool) error {
		if index != 2 {
			t.Fatal(index)
		}
		if add {
			adds++
			nics[0].addrs = append(nics[0].addrs, p.Addr())
		} else {
			dels++
			nics[0].addrs = slices.DeleteFunc(nics[0].addrs, func(a netip.Addr) bool { return a == p.Addr() })
		}
		return nil
	}}
	q := Request{Action: "add_alias", NIC: "eth0", TargetIP: "192.168.8.241"}
	got, err := s.run(q)
	if err != nil || len(got.Aliases) != 1 || got.Aliases[0].CIDR != "192.168.8.242/24" {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err = s.run(q); err != nil || adds != 1 {
		t.Fatalf("重复挂载：%d %v", adds, err)
	}
	for _, bad := range []Request{
		{Action: "add_alias", NIC: "eth0;id", TargetIP: "192.168.8.3"},
		{Action: "add_alias", NIC: "lo", TargetIP: "192.168.8.3"},
		{Action: "add_alias", NIC: "eth0", TargetIP: "19.0.0.199"},
		{Action: "add_alias", NIC: "eth0", CIDR: "192.168.50.240/8"},
		{Action: "del_alias", NIC: "eth0", CIDR: "192.168.8.240/24"},
	} {
		if _, err = s.run(bad); err == nil {
			t.Fatalf("非法操作未拒绝：%+v", bad)
		}
	}
	if _, err = s.run(Request{Action: "add_alias", NIC: "eth0", CIDR: "169.254.25.240/24"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.run(Request{Action: "del_alias", NIC: "eth0", CIDR: "169.254.25.240/24"}); err != nil || dels != 1 {
		t.Fatal(dels, err)
	}
	if err = serve(strings.NewReader(""), io.Discard, &s); err != nil || len(s.records) != 0 || dels != 2 || len(nics[0].addrs) != 2 {
		t.Fatalf("助手读到 EOF 后未清理本轮地址：%+v %v", s.records, err)
	}
}
