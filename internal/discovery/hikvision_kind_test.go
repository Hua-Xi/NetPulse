package discovery

import "testing"

func TestHikvisionSADPModelKinds(t *testing.T) {
	for _, tc := range []struct{ model, want string }{
		{"DS-K1T6QT-F71AM", "人脸/门禁一体机"}, {"DS-K1A200", "人脸/门禁一体机"},
		{"DS-K2604", "门禁控制器"},
		{"DS-KV8113", "可视对讲"}, {"DS-KH6350", "可视对讲"}, {"DS-KD8003", "可视对讲"},
		{"DS-7104HQHI", "录像机"}, {"DS-8124HF", "录像机"}, {"DS-9608NI", "录像机"}, {"iDS-7208HUHI", "录像机"},
		{"DS-2DE4215", "球机"}, {"DS-2DF8225", "球机"}, {"DS-2DC4220", "球机"},
		{"DS-2TD2617", "热成像"}, {"DS-2XE6225", "防爆摄像机"}, {"DS-2XC6225", "防爆摄像机"},
		{"DS-2CD2347", "摄像机"}, {"DS-7T", ""},
	} {
		body := []byte("<ProbeMatch><IPv4Address>192.0.2.20</IPv4Address><DeviceDescription>" + tc.model + "</DeviceDescription></ProbeMatch>")
		found := Parse("SADP", body, "192.0.2.20")
		if len(found) != 1 || found[0].Kind != tc.want {
			t.Errorf("model %s: got %+v, want %q", tc.model, found, tc.want)
		}
	}
}
