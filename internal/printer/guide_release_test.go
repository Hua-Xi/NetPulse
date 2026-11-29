package printer

import (
	"encoding/json"
	"testing"
)

func TestGuideCaseRetainsWireFormat(t *testing.T) {
	entries := Search("")
	if len(entries) != 25 {
		t.Fatal(len(entries))
	}
	data, err := json.Marshal(entries[0])
	if err != nil {
		t.Fatal(err)
	}
	var value GuideCase
	if err = json.Unmarshal(data, &value); err != nil || value.ID != entries[0].ID || value.Title == "" || value.Source == "" {
		t.Fatal(value, err)
	}
}
