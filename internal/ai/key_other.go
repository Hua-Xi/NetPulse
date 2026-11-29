//go:build !windows

package ai

import "errors"

func protect([]byte) ([]byte, error) { return nil, errors.New("此系统未配置安全密钥存储") }
func unprotect([]byte) ([]byte, error) {
	return nil, errors.New("此系统未配置安全密钥存储")
}
