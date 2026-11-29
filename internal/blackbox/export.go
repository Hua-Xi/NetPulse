package blackbox

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Write even a week of alternating outages without holding all events in memory.
func (r *Recorder) ExportTimeline(path string, hours int) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".netpulse-timeline-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	w := bufio.NewWriter(f)
	if _, e = fmt.Fprintf(w, "\ufeffNetPulse 最近 %d 小时内出现的故障段\n", hours); e != nil {
		return e
	}
	n := 0
	e = r.walk(hours, -1, func(v Event) error {
		n++
		_, err := fmt.Fprintf(w, "%s — %s  %s  %s  %d 轮  峰值 %.2f ms  最高丢包 %.2f%%\n", time.Unix(v.Start, 0).Format(time.RFC3339), time.Unix(v.End, 0).Format(time.RFC3339), v.Target, v.Kind, v.Rounds, v.Peak, v.Loss)
		return err
	})
	if e != nil {
		return e
	}
	if _, e = fmt.Fprintf(w, "共 %d 段\n", n); e != nil {
		return e
	}
	if e = w.Flush(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
