package snmpaudit

import (
	"context"
	"testing"
)

func TestWalkColumnsRejectsUnrelatedObjectsBeforeDial(t *testing.T) {
	for _, roots := range [][]string{nil, {"1.3.6.1.2.1.1.5", "1.3.6.1.4.1.999.1"}} {
		if _, err := WalkColumns(context.Background(), "192.168.0.2", []byte("sample"), roots); err == nil {
			t.Fatal("accepted unlisted table")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := WalkColumns(ctx, "192.168.0.2", []byte("sample"), []string{"1.3.6.1.2.1.1.5"}); err == nil {
		t.Fatal("canceled read succeeded")
	}
}
