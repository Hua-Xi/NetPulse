package handover

import (
	"errors"
	"math"
)

type Installation struct {
	Input
	DiskCount int     `json:"diskCount"`
	DiskTB    float64 `json:"diskTB"`
}
type Capacity struct {
	Estimate
	RetentionDays float64 `json:"retentionDays"`
}

func Size(v Installation) (Capacity, error) {
	r, e := Calculate(v.Input)
	if e != nil {
		return Capacity{}, e
	}
	if v.DiskCount == 0 && v.DiskTB == 0 {
		return Capacity{Estimate: r}, nil
	}
	if v.DiskCount < 1 || v.DiskCount > 1024 || v.DiskTB <= 0 || v.DiskTB > 1000 {
		return Capacity{}, errors.New("请填写有效的磁盘数量和单盘容量")
	}
	n := v.DiskCount
	switch v.RAID {
	case "raid1":
		if n < 2 || n%2 != 0 {
			return Capacity{}, errors.New("镜像按成对磁盘计算，请填写偶数块盘")
		}
		n /= 2
	case "raid5":
		if n < 3 {
			return Capacity{}, errors.New("RAID5 至少需要 3 块磁盘")
		}
		n--
	}
	rate := v.Mbps
	if rate == 0 {
		rate = r.VideoMbps / float64(v.Cameras)
	}
	if !(rate > 0) {
		return Capacity{}, errors.New("录像码率必须大于零")
	}
	days := float64(n) * v.DiskTB / (rate * float64(v.Cameras) * 0.0108)
	if math.IsInf(days, 0) {
		return Capacity{}, errors.New("码率超出范围")
	}
	if days > math.MaxFloat64/100 {
		return Capacity{}, errors.New("录像天数超出范围")
	}
	return Capacity{r, round(days)}, nil
}
