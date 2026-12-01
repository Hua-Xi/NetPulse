package site

import (
	"sort"
	"time"
)

func ObservationTime(raw string) time.Time {
	for _, format := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if at, err := time.Parse(format, raw); err == nil {
			return at
		}
	}
	return time.Time{}
}

func SortScans(scans []Scan) {
	sort.SliceStable(scans, func(i, j int) bool {
		return ObservationTime(scans[i].Time).Before(ObservationTime(scans[j].Time))
	})
}
