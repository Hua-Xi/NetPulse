package knowledge

import "testing"

func TestDesktopDictionaries(t *testing.T) {
	all := SearchManual("", "")
	vendors := map[string]bool{}
	for _, v := range all {
		vendors[v.Vendor] = true
	}
	if len(all) != 66 || len(vendors) != 6 || len(logRules) != 90 {
		t.Fatal(len(all), len(vendors), len(logRules))
	}
	if len(SearchManual("huawei", "vlan")) == 0 || len(SearchManual("other", "")) != 0 {
		t.Fatal("filter")
	}
	if !TranslateLog("notice STP_DETECTTC").Matched || TranslateLog("unknown specimen").Matched {
		t.Fatal("translate")
	}
}
