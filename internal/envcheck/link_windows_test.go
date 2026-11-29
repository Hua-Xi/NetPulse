//go:build windows

package envcheck

import "testing"

func TestWinINetReadOnly(t *testing.T) {
	info, err := ReadProxy()
	if err != nil {
		t.Fatalf("InternetQueryOptionW: %v", err)
	}
	if info.Manual && info.SavedDisabled {
		t.Fatal("conflicting proxy flags")
	}
}
