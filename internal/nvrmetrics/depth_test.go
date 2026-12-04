// SPDX-License-Identifier: GPL-3.0-only
package nvrmetrics

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestInspectionDepthAndLockout(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		sec  int
		tone string
	}{{30, "good"}, {31, "warn"}, {300, "warn"}, {301, "bad"}} {
		_, tone := clock(values{"localtime": {now.Add(time.Duration(c.sec) * time.Second).Format(time.RFC3339)}}, now)
		if tone != c.tone {
			t.Fatal(c, tone)
		}
	}
	denied := errors.New("403")
	notFound := errors.New("404")
	calls := 0
	d, e := inspectDepth(context.Background(), "hikvision", func(_ context.Context, path string) ([]byte, error) {
		calls++
		switch path {
		case "/ISAPI/System/Network/EHome":
			return nil, notFound
		case "/ISAPI/System/Network/ISUP", "/ISAPI/System/Network/GB28181Service", "/ISAPI/System/Network/EZVIZ":
			return []byte("<config><enabled>true</enabled><ipAddress>10.0.0.8</ipAddress><portNo>7660</portNo><deviceID>3402001</deviceID><registerStatus>registered</registerStatus><password>secret</password></config>"), nil
		case "/ISAPI/ContentMgmt/record/tracks":
			return []byte("<TrackList><Track><id>2</id><enabled>false</enabled></Track><Track><id>1</id><enabled>true</enabled><actionRecordingMode>CMR</actionRecordingMode><scheduleType>alltime</scheduleType></Track></TrackList>"), nil
		case "/ISAPI/System/time":
			return []byte("<Time><timeMode>NTP</timeMode><localTime>" + time.Now().Format(time.RFC3339) + "</localTime></Time>"), nil
		case "/ISAPI/System/time/ntpServers":
			return []byte("<config><hostName>ntp.test</hostName></config>"), nil
		}
		t.Fatal(path)
		return nil, nil
	}, func(e error) bool { return e == denied })
	if e != nil || calls != 7 || len(d.Platforms) != 4 || d.Platforms[0].State != Unknown || d.Platforms[1].Registration != "在线" || d.Platforms[2].ID != "3402001" || d.Platforms[3].State != "启用" || d.NTP != "ntp.test" || d.ClockTone != "good" || !strings.Contains(d.Recording, "全天定时 1") || len(d.Disabled) != 1 {
		t.Fatal(d, calls, e)
	}
	for _, err := range []error{errors.New("401"), denied} {
		calls = 0
		_, e = inspectDepth(context.Background(), "hikvision", func(context.Context, string) ([]byte, error) { calls++; return nil, err }, func(e error) bool { return e == err })
		if e != err || calls != 1 {
			t.Fatal(calls, e)
		}
	}
	p := platform("GB28181", fields([]byte("table.GB28181.Enable=true\ntable.GB28181.ServerIP=10.0.0.2\ntable.GB28181.Port=5060"), true))
	if p.Host != "10.0.0.2" || p.Port != "5060" || p.State != "启用" {
		t.Fatal(p)
	}
}
