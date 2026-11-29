package envcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckHasStableJSONAndCapabilities(t *testing.T) {
	r := Check(t.TempDir())
	if r.OS == "" || r.Arch == "" || r.CheckedAt == "" {
		t.Fatal("missing environment identity")
	}
	if !r.Capabilities.TCP || !r.Capabilities.HTTP {
		t.Fatal("basic engines disabled by optional components")
	}
	if r.Interfaces == nil || r.Checks == nil {
		t.Fatal("JSON collections must not be null")
	}
	data, err := json.Marshal(r)
	if err != nil || !json.Valid(data) {
		t.Fatal("invalid JSON", err)
	}
	for _, c := range r.Checks {
		if c.Status != "ok" && c.Status != "warn" && c.Status != "info" {
			t.Fatal(c)
		}
	}
}

func TestCheckDoesNotCreateOrAlterDataDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "not-created")
	r := Check(missing)
	if r.DataDir != missing {
		t.Fatal("data path changed")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("environment check must remain read-only", err)
	}
}
