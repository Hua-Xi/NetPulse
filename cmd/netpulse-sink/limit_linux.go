// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"fmt"
	"syscall"
)

func fileLimit() string {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		return "无法读取文件描述符上限，可运行 ulimit -n 查看 shell 限制"
	}
	return fmt.Sprintf("当前进程文件描述符上限：软 %d，硬 %d（shell 可用 ulimit -n 查询）", limit.Cur, limit.Max)
}
