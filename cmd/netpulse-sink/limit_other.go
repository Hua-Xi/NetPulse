//go:build !linux

// SPDX-License-Identifier: GPL-3.0-only
package main

func fileLimit() string {
	return "Linux 部署可用 ulimit -n 查询文件描述符上限"
}
