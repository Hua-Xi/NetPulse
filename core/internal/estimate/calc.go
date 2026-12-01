package handover

import (
	"errors"
	"math"
	"strings"
)

type Input struct {
	Cameras    int     `json:"cameras"`
	Resolution string  `json:"resolution"`
	Codec      string  `json:"codec"`
	Mbps       float64 `json:"mbps"`
	Days       int     `json:"days"`
	RAID       string  `json:"raid"`
	Domes      int     `json:"domes"`
	Bullets    int     `json:"bullets"`
	APs        int     `json:"aps"`
	BudgetW    float64 `json:"budgetW"`
}
type Estimate struct {
	VideoMbps   float64 `json:"videoMbps"`
	GBMargin    float64 `json:"gbMargin"`
	TenGBMargin float64 `json:"tenGbMargin"`
	StorageTB   float64 `json:"storageTB"`
	Disks4      int     `json:"disks4"`
	Disks8      int     `json:"disks8"`
	Disks16     int     `json:"disks16"`
	PoEW        float64 `json:"poeW"`
	PoEPercent  float64 `json:"poePercent"`
	PoEWarning  bool    `json:"poeWarning"`
	GigOver     bool    `json:"gigOver"`
	TenGigOver  bool    `json:"tenGigOver"`
}

func round(n float64) float64 { return math.Round(n*100) / 100 }
func Calculate(v Input) (Estimate, error) {
	var r Estimate
	if v.Cameras < 1 || v.Cameras > 65535 || v.Days < 1 || v.Days > 3660 || !(v.Mbps >= 0 && v.Mbps <= 1000) || !(v.BudgetW > 0 && v.BudgetW <= 1000000) {
		return r, errors.New("请核对路数、录像天数、单路码率和额定功率")
	}
	for _, n := range []int{v.Domes, v.Bullets, v.APs} {
		if n < 0 || n > 65535 {
			return r, errors.New("设备数量超出范围")
		}
	}
	rate := v.Mbps
	if rate == 0 {
		rate = map[string]float64{"1080P": 4, "4MP": 8, "4K": 16}[strings.ToUpper(v.Resolution)]
		switch strings.ToUpper(strings.ReplaceAll(v.Codec, ".", "")) {
		case "H265":
			rate *= 0.625
		case "H264":
		default:
			return r, errors.New("请选择编码格式")
		}
		if rate == 0 {
			return r, errors.New("请选择分辨率或填写实测码率")
		}
	}
	r.VideoMbps = rate * float64(v.Cameras)
	r.GBMargin = round(940 - r.VideoMbps)
	r.TenGBMargin = round(9400 - r.VideoMbps)
	r.GigOver = r.VideoMbps > 940
	r.TenGigOver = r.VideoMbps > 9400
	tb := r.VideoMbps * 0.0108 * float64(v.Days)
	disks := func(size int) int {
		n := int(math.Ceil(tb / float64(size)))
		switch v.RAID {
		case "raid1":
			return 2 * n
		case "raid5":
			return max(3, n+1)
		}
		return n
	}
	switch v.RAID {
	case "none", "raid1", "raid5":
	default:
		return r, errors.New("请选择 RAID 方式")
	}
	r.Disks4 = disks(4)
	r.Disks8 = disks(8)
	r.Disks16 = disks(16)
	r.StorageTB = round(tb)
	r.VideoMbps = round(r.VideoMbps)
	r.PoEW = float64(30*v.Domes + 12*v.Bullets + 18*v.APs)
	r.PoEPercent = round(100 * r.PoEW / v.BudgetW)
	r.PoEWarning = r.PoEW >= 0.8*v.BudgetW
	return r, nil
}
