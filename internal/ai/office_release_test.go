package ai

import "testing"

func TestOfficeToolsHaveReadOnlyScope(t *testing.T) {
	r := NewRegistry(nil, nil)
	for _, name := range []string{"run_printer_audit", "run_office_mystery"} {
		tool, _, err := r.check(name, "{}")
		if err != nil || tool.Risk != ReadOnly {
			t.Fatal(name, err)
		}
		if _, _, err = r.check(name, `{"confirmed":true,"action":"clear_queue"}`); err == nil {
			t.Fatal("accepted administrative operation", name)
		}
	}
}
