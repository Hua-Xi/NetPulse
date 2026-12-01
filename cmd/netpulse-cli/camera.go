package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/storage"
)

func cameraCLI(args []string, input io.Reader, out, errout io.Writer) error {
	f := flag.NewFlagSet("cctv-batch", flag.ContinueOnError)
	f.SetOutput(errout)
	file := f.String("file", "", "JSON 文件，包含 devices 和 change，不含账号密码")
	apply := f.Bool("apply", false, "预览后确认下发，使用当前现场加密保存的设备凭据")
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *file == "" || f.NArg() != 0 {
		return errors.New("用法：cctv-batch -file 点位.json [-apply]")
	}
	src, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer src.Close()
	meta, err := src.Stat()
	if err != nil || !meta.Mode().IsRegular() || meta.Size() > 512<<10 {
		return errors.New("配置文件须小于 512 KiB")
	}
	var req struct {
		Devices []cctvprov.Device `json:"devices"`
		Change  cctvprov.Change   `json:"change"`
	}
	dec := json.NewDecoder(io.LimitReader(src, (512<<10)+1))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&req); err != nil {
		return errors.New("配置文件格式有误，请核对 devices 和 change 字段")
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("配置文件末尾含多余内容")
	}
	db, err := storage.Open(filepath.Join(homeDir(), "history.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	var desk cameradesk.Desk
	p, err := desk.Prepare(ctx, db, req.Devices, req.Change, cameradesk.Login{})
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if err = enc.Encode(p.Rows); err != nil || !*apply {
		return err
	}
	if req.Change.RotatePassword {
		return errors.New("改密码请使用桌面密码框，以免泄露在命令行或文件里")
	}
	fmt.Fprintln(errout, "请核对上面逐台列出的变更。确认后输入「执行」，其余输入会取消。")
	answer, err := bufio.NewReader(io.LimitReader(input, 80)).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	if strings.TrimSpace(answer) != "执行" {
		return errors.New("已取消")
	}
	result, err := desk.Apply(ctx, db, p.Ticket, cameradesk.Login{ConfirmReboot: req.Change.Reboot})
	if len(result) > 0 {
		if e := enc.Encode(result); e != nil {
			return e
		}
	}
	return err
}
