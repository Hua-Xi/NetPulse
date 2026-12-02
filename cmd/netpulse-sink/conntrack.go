// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
)

func conntrackNumber(files fs.FS, name string) (uint64, error) {
	raw, err := fs.ReadFile(files, name)
	if err != nil {
		return 0, fmt.Errorf("读取 %s 失败，请确认本机使用 Linux conntrack 且有读取权限：%w", name, err)
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s 不是有效的非负整数", name)
	}
	return n, nil
}

func printConntrack(out io.Writer, platform string, files fs.FS) error {
	if platform != "linux" {
		return errors.New("读取 conntrack 计数需要在实际承担转发的 Linux 设备上运行")
	}
	used, err := conntrackNumber(files, "nf_conntrack_count")
	if err != nil {
		return err
	}
	total, err := conntrackNumber(files, "nf_conntrack_max")
	if err != nil {
		return err
	}
	if total == 0 {
		return errors.New("nf_conntrack_max 为零，无法计算余量")
	}
	var remaining uint64
	if used < total {
		remaining = total - used
	}
	fmt.Fprintln(out, "本机所在网络命名空间的 conntrack 表（含 NAT 和其他受跟踪流量）。请在实际转发设备上读取。")
	fmt.Fprintf(out, "表上限 %d，当前已用 %d，剩余 %d，剩余占比 %.1f%%\n", total, used, remaining, float64(remaining)*100/float64(total))
	return nil
}
