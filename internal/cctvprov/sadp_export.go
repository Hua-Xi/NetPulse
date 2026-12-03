package cctvprov

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"netpulse/internal/hik400"
)

// A recognizable timestamp is required so a longer serial sharing a prefix
// cannot accidentally select another camera's file. Other vendor naming
// conventions can still be selected explicitly by the operator.
var exportTimestamp = regexp.MustCompile(`^(?:19|20)[0-9]{2}[-_.]?[01][0-9][-_.]?[0-3][0-9](?:[ T_.-]?[0-2][0-9][-_.]?[0-5][0-9](?:[-_.]?[0-5][0-9](?:[._-]?[0-9]{1,3})?)?)?$`)

// ReadSADPExport follows the documented SADP filename convention
// "<device serial>-<system time>.xml" and recognizes "<short serial>.xml"
// for plain 400 requests with a matching full serial. Only the selected folder is
// read. A second export for the same device requires manual file selection.
func ReadSADPExport(dir, ip, serial string) (RecoveryFile, error) {
	var out RecoveryFile
	if !serialName.MatchString(serial) && !hik400.ValidSerial(serial) {
		return out, errors.New("请先核对设备序列号")
	}
	folder, err := os.Open(dir)
	if err != nil {
		return out, errors.New("无法打开所选导出目录")
	}
	defer folder.Close()
	entries, err := folder.ReadDir(4097)
	if err != nil && err != io.EOF || len(entries) > 4096 {
		return out, errors.New("导出目录过大或无法读取，请直接选择原厂 XML")
	}
	var match os.FileInfo
	shortMatch := false
	for _, entry := range entries {
		stem, ext := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())), filepath.Ext(entry.Name())
		if !strings.EqualFold(ext, ".xml") {
			continue
		}
		short := hik400.ValidSerial(serial) && strings.EqualFold(stem, serial[len(serial)-9:])
		dated := len(stem) > len(serial)+1 && strings.EqualFold(stem[:len(serial)], serial) && stem[len(serial)] == '-' && exportTimestamp.MatchString(stem[len(serial)+1:])
		if !short && !dated {
			continue
		}
		// In particular, do not follow a reparse point in an export folder.
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if match != nil {
			return out, errors.New("同一序列号有多份申请，请按导出时间手工选择 XML")
		}
		match, shortMatch = info, short
	}
	if match == nil {
		return out, errors.New("目录中没有与所选序列号匹配的原厂导出，请核对设备或手工选 XML")
	}
	f, err := os.Open(filepath.Join(dir, match.Name()))
	if err != nil {
		return out, errors.New("无法打开匹配的原厂 XML")
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(actual, match) || !actual.Mode().IsRegular() || actual.Size() < 1 || actual.Size() > 128<<10 {
		return out, errors.New("导出文件已变化、为空或超过 128 KiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, 128<<10+1))
	if err != nil || int64(len(data)) != actual.Size() {
		return out, errors.New("导出尚未完成，请稍后重试")
	}
	// A nine-character filename alone cannot distinguish two full serials.
	if shortMatch && bytes.IndexByte(data, '<') >= 0 {
		return out, errors.New("短序列号文件名须配合含完整序列号的海康 400 纯文本申请使用")
	}
	out = RecoveryFile{IP: ip, Serial: serial, XML: data}
	if err := ValidateRecoveryFiles([]RecoveryFile{out}); err != nil {
		return RecoveryFile{}, err
	}
	return out, nil
}
