package diag

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
)

//go:embed oui.csv
var builtinOUI []byte

var ouiMu sync.RWMutex
var ouiPrefixes = func() map[string]string {
	m, err := parseOUI(builtinOUI)
	if err != nil {
		panic(err)
	}
	return m
}()

// LookupVendor uses the offline IEEE MA-L prefix table. Unknown prefixes
// remain unknown; an OUI describes the registered organization, not a reliable
// device model, and locally administered addresses do not identify a vendor.
func LookupVendor(mac string) string {
	address, err := net.ParseMAC(mac)
	if err != nil || len(address) < 6 {
		return "未知厂商"
	}
	if address[0]&1 != 0 {
		return "组播 / 广播地址"
	}
	if address[0]&2 != 0 {
		return "本地管理 / 随机 MAC"
	}
	prefix := strings.ToUpper(hex.EncodeToString(address[:3]))
	ouiMu.RLock()
	vendor, ok := ouiPrefixes[prefix]
	ouiMu.RUnlock()
	if !ok {
		return "未知厂商（离线前缀库未收录）"
	}
	return vendor
}

// LoadOUI atomically replaces the prefix table after validating a user-managed
// CSV with prefix,vendor columns. Failure preserves the built-in/current table.
func LoadOUI(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16*1024*1024+1))
	if err != nil {
		return err
	}
	if len(data) > 16*1024*1024 {
		return errors.New("OUI 前缀库超过 16 MiB 上限")
	}
	prefixes, err := parseOUI(data)
	if err != nil {
		return err
	}
	ouiMu.Lock()
	ouiPrefixes = prefixes
	ouiMu.Unlock()
	return nil
}

func parseOUI(data []byte) (map[string]string, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = 2
	header, err := r.Read()
	if err != nil || len(header) != 2 || header[0] != "prefix" || header[1] != "vendor" {
		return nil, errors.New("OUI CSV 表头必须是 prefix,vendor")
	}
	result := map[string]string{}
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		prefix := strings.ToUpper(strings.TrimSpace(row[0]))
		vendor := strings.TrimSpace(row[1])
		if len(prefix) != 6 || vendor == "" || len(vendor) > 512 {
			return nil, errors.New("OUI 前缀或厂商字段无效")
		}
		if _, err := hex.DecodeString(prefix); err != nil {
			return nil, errors.New("OUI 前缀必须为六位十六进制")
		}
		result[prefix] = vendor
	}
	if len(result) == 0 {
		return nil, errors.New("OUI 前缀库为空")
	}
	return result, nil
}
