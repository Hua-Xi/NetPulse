package printer

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// No queue or driver is required. Windows can run with the spooler intentionally disabled.
func TestLocalEvidenceContract(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var r Report
	if err := local(ctx, &r); err != nil {
		t.Fatal(err)
	}
	if r.OS == "" || r.Bits == "" || r.Spooler == "" {
		t.Fatal("missing OS/service state")
	}
	for _, e := range r.Events {
		if e.Code != "" && !hexCode.MatchString(e.Code) {
			t.Fatalf("unexpected event payload")
		}
	}
	for _, q := range r.Queues {
		if q.Name == "" || q.Port == "" {
			t.Fatal("queue mapping incomplete")
		}
	}
}

func TestEmptyQueueRejectsBeforeCancellation(t *testing.T) {
	// Mock both side-effecting commands and the queue provider. Even a regression
	// cannot cancel a job or restart a service on the test machine.
	const stub = "$ErrorActionPreference='Stop'\nfunction Get-CimInstance {param($Query); if($Query -like '*FROM Win32_Printer'){[pscustomobject]@{Name='NetPulse Mock';PortName='USB001';Local=$true;Network=$false}}}\nfunction Invoke-CimMethod {throw 'unexpected cancellation'}\nfunction Restart-Service {throw 'unexpected restart'}\n"
	req, _ := json.Marshal(RepairRequest{Queue: "NetPulse Mock", Action: "clear_queue", Confirmed: true})
	b, e := shell(context.Background(), stub+repairScript, req)
	var result string
	if e != nil || json.Unmarshal(b, &result) != nil || (!strings.Contains(result, "没有待打印任务") && !strings.Contains(result, "以管理员身份运行，再确认")) {
		t.Fatal("empty queue protection", result, e)
	}
}
