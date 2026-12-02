// SPDX-License-Identifier: GPL-3.0-only
package playbook

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

const MaxBundleBytes = 4 << 20
const MaxBundleFiles = 64

type ImportFile struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// VisitImport reads JSON documents in place, including inside repository folders.
// A broken tree is reported individually. No archive member is written to disk.
func VisitImport(files []ImportFile, visit func(string, []byte) error) ([]string, error) {
	if len(files) > MaxBundleFiles {
		return nil, errors.New("每次最多选择 64 个文件")
	}
	total := 0
	for _, f := range files {
		if len(f.Data) > MaxBundleBytes-total {
			return nil, errors.New("所选文件合计超过 4 MiB")
		}
		total += len(f.Data)
	}
	var issues []string
	count, used := 0, 0
	limit := errors.New("已达到本次导入上限（64 个剧本或展开后 4 MiB），其余文件已跳过")
	accept := func(name string, b []byte) {
		if err := visit(name, b); err != nil {
			issues = append(issues, name+"："+err.Error())
		}
	}
	for _, f := range files {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".zip") && !bytes.HasPrefix(f.Data, []byte("PK\x03\x04")) {
			if count >= MaxBundleFiles || len(f.Data) > MaxBundleBytes-used {
				issues = append(issues, limit.Error())
				break
			}
			count++
			used += len(f.Data)
			accept(f.Name, f.Data)
			continue
		}
		z, err := zip.NewReader(bytes.NewReader(f.Data), int64(len(f.Data)))
		if err != nil {
			issues = append(issues, f.Name+"：无法读取 ZIP")
			continue
		}
		found := false
		for _, entry := range z.File {
			if entry.FileInfo().IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name), ".json") || strings.HasPrefix(entry.Name, "__MACOSX/") {
				continue
			}
			found = true
			if count >= MaxBundleFiles {
				return append(issues, limit.Error()), nil
			}
			count++
			label := fmt.Sprintf("%s / %s", f.Name, entry.Name)
			if entry.UncompressedSize64 > MaxTreeBytes {
				issues = append(issues, label+"：剧本超过 128 KiB")
				continue
			}
			r, err := entry.Open()
			if err != nil {
				issues = append(issues, label+"：无法打开 ZIP 条目")
				continue
			}
			b, err := io.ReadAll(io.LimitReader(r, MaxTreeBytes+1))
			r.Close()
			if len(b) > MaxBundleBytes-used {
				return append(issues, limit.Error()), nil
			}
			used += len(b)
			if err != nil || len(b) > MaxTreeBytes {
				issues = append(issues, label+"：条目损坏或过大")
				continue
			}
			accept(label, b)
		}
		if !found {
			issues = append(issues, f.Name+"：包内没有剧本 JSON")
		}
	}
	return issues, nil
}
