package fiber

import (
	"errors"
	"math"
)

type Spec struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	SensitivityDBm  float64 `json:"sensitivityDBm"`
	OverloadDBm     float64 `json:"overloadDBm"`
	WavelengthNM    int     `json:"wavelengthNM"`
	AttenuationDBKm float64 `json:"attenuationDBKm"`
}

// Receiver specifications are profile-specific. Attenuation values are planning allowances.
// Sources: Cisco SFP C78-366584 and SFP+ C78-455693, FS SFP1G-LX-31-20km,
// Goldenstar PG212PC4 XPON V1.0 downstream optical specifications.
func Specs() []Spec {
	return []Spec{
		{"1g-sm-10", "千兆单模 10 km · LX/LH", -20, -3, 1310, 0.35},
		{"1g-sm-20", "千兆单模 20 km · FS LX", -23, -3, 1310, 0.35},
		{"1g-sm-40", "千兆单模 40 km · EX", -22, 1, 1310, 0.35},
		{"1g-mm-550", "千兆多模 550 m · SX", -17, 0, 850, 3.5},
		{"10g-sm-10", "万兆单模 10 km · LR", -14.4, 0.5, 1310, 0.35},
		{"10g-mm-300", "万兆多模 300 m · SR", -9.9, -1, 850, 3.5},
		{"gpon", "GPON 光猫下行 · PG212PC4 B+", -28, -8, 1490, 0.25},
		{"epon", "EPON 光猫下行 · PG212PC4 PX20+", -27, -3, 1490, 0.25},
	}
}

type PowerInput struct {
	SpecID     string   `json:"specId"`
	RxDBm      float64  `json:"rxDBm"`
	TxDBm      *float64 `json:"txDBm,omitempty"`
	LengthKM   *float64 `json:"lengthKm,omitempty"`
	Connectors int      `json:"connectors"`
	Splices    int      `json:"splices"`
}
type PowerResult struct {
	Grade       string   `json:"grade"`
	Conclusion  string   `json:"conclusion"`
	MarginDB    float64  `json:"marginDB"`
	LossDB      *float64 `json:"lossDB,omitempty"`
	ExpectedDB  *float64 `json:"expectedDB,omitempty"`
	DeviationDB *float64 `json:"deviationDB,omitempty"`
	Note        string   `json:"note"`
}

func rounded(x float64) float64    { return math.Round(x*1000) / 1000 }
func ptr(x float64) *float64       { v := rounded(x); return &v }
func valid(x, lo, hi float64) bool { return x >= lo && x <= hi }

func Calculate(v PowerInput) (PowerResult, error) {
	var r PowerResult
	var spec Spec
	for _, s := range Specs() {
		if s.ID == v.SpecID {
			spec = s
			break
		}
	}
	if spec.ID == "" {
		return r, errors.New("请选择光模块规格")
	}
	if !valid(v.RxDBm, -100, 35) || v.TxDBm != nil && !valid(*v.TxDBm, -100, 35) || v.LengthKM != nil && !valid(*v.LengthKM, 0, 10000) || v.Connectors < 0 || v.Connectors > 10000 || v.Splices < 0 || v.Splices > 10000 {
		return r, errors.New("请核对光功率、公里数和接头数量")
	}
	margin := v.RxDBm - spec.SensitivityDBm
	r.MarginDB = rounded(margin)
	switch {
	case v.RxDBm >= spec.OverloadDBm:
		r.Grade = "overload"
		r.Conclusion = "收光太强，有过载风险。核对模块上限后选用衰减器。"
	case margin < 0:
		r.Grade = "weak"
		r.Conclusion = "收光低于接收灵敏度，可能严重弱光或断纤。先核对发光，再分段测量。"
	case margin < 3:
		r.Grade = "marginal"
		r.Conclusion = "收光临界，余量不足 3 dB。建议擦端面、换跳纤后复测。"
	default:
		r.Grade = "healthy"
		r.Conclusion = "收光在这款模块的正常范围内。"
	}
	r.Note = "理论预算按每对法兰 0.5 dB、每个熔接点 0.1 dB 估算；实际门限以模块铭牌为准。"
	if v.TxDBm != nil {
		r.LossDB = ptr(*v.TxDBm - v.RxDBm)
		if *r.LossDB < 0 {
			r.Note += " 实测损耗为负，请核对同方向、同波长的两端读数。"
		}
	}
	if v.LengthKM != nil {
		r.ExpectedDB = ptr(*v.LengthKM*spec.AttenuationDBKm + float64(v.Connectors)*0.5 + float64(v.Splices)*0.1)
		if v.SpecID == "gpon" || v.SpecID == "epon" {
			r.Note += " 分光器插损未计入理论预算，PON 偏差还需扣除分光器损耗。"
		}
		if r.LossDB != nil {
			r.DeviationDB = ptr(*r.LossDB - *r.ExpectedDB)
		}
	}
	return r, nil
}
