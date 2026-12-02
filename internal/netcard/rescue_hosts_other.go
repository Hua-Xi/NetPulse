//go:build !windows

package netcard

import "errors"

func systemHostsPath() (string, error) { return "", errors.New("hosts 管理仅支持 Windows") }
func replaceHostsFile(string, string, string) error {
	return errors.New("hosts 管理仅支持 Windows")
}
