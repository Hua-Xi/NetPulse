package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/netip"
	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/handover"
	"netpulse/internal/nvr"
	"netpulse/internal/storage"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

func nvrCLI(args []string, out, errout io.Writer) error {
	f := flag.NewFlagSet("nvr", flag.ContinueOnError)
	f.SetOutput(errout)
	ip := f.String("target", "", "录像机 IPv4 地址")
	vendor := f.String("vendor", "", "hikvision / dahua，留空从现场台账读取")
	base := f.String("base", "", "本机录像机的管理地址（含端口）")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	addr, err := netip.ParseAddr(*ip)
	if err != nil || !addr.Is4() || f.NArg() != 0 {
		return errors.New("用法：nvr -target 录像机IP [-vendor hikvision|dahua] [-base 管理地址]")
	}
	db, err := storage.Open(filepath.Join(homeDir(), "history.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if *vendor == "" {
		*vendor, err = cameradesk.NVRVendor(ctx, db, *ip)
		if err != nil {
			return err
		}
	}
	if *vendor != "hikvision" && *vendor != "dahua" {
		return errors.New("请选择海康 hikvision 或大华 dahua")
	}
	dev := cctvprov.Device{IP: *ip, Vendor: *vendor, BaseURL: *base}
	cr, err := cameradesk.Credentials(ctx, db, dev, cameradesk.Login{})
	if err != nil {
		return errors.New("请先在桌面 NVR 体检中为此管理地址加密保存账号")
	}
	r, err := nvr.Read(ctx, dev, cr)
	if err != nil {
		return err
	}
	if err = handover.SaveNVR(ctx, db, dev.IP, r); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(r)
}
