package snmpaudit

import (
	"context"
	"errors"
	"testing"
)

func TestPowerBudgetAndMeasuredPowerOnly(t *testing.T) {
	tbl := tables{pse + "3": {"1.2": signed(2)}, pse + "6": {"1.1": signed(3), "1.2": signed(4), "1.3": signed(2), "2.1": signed(6)}, pse + "10": {"1.1": signed(1)}, mainPSE + "2": {"1": signed(100), "2": signed(0)}, mainPSE + "4": {"1": signed(85), "2": signed(6)}, h3cWatts: {"1.1": signed(7530)}}
	walk := func(ctx context.Context, s string) (column, error) { return tbl[s], nil }
	r, e := readPoE(context.Background(), walk, "1.3.6.1.4.1.25506.1")
	if e != nil || len(r.Ports) != 4 || len(r.Budgets) != 2 {
		t.Fatal(r, e)
	}
	if *r.Budgets[0].Percent != 85 || r.Budgets[1].Percent != nil || r.Ports[1].Note != "未开放单口实测瓦数" || r.Ports[0].State != "Delivering" || *r.Ports[0].Watts != 7.53 || *r.Ports[0].Class != 0 || r.Ports[1].State != "Disabled" || r.Ports[2].State != "Searching" || r.Ports[3].State != "Fault" {
		t.Fatal(r)
	}
	tbl[huaweiWatts] = column{"1": signed(2000)}
	v, _ := readPoE(context.Background(), walk, "1.3.6.1.4.1.2011.1")
	if len(v.Ports) != 5 || v.Ports[0].Watts != nil || *v.Ports[4].Watts != 2 {
		t.Fatal(v)
	}
	tbl[ciscoWatts] = column{"1.1": signed(0)}
	v, _ = readPoE(context.Background(), walk, "1.3.6.1.4.1.9.1")
	if *v.Ports[0].Watts != 0 {
		t.Fatal(v)
	}
	_, e = readPoE(context.Background(), func(context.Context, string) (column, error) { return nil, context.Canceled }, "")
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
