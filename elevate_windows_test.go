//go:build windows

package main

import (
	"errors"
	"os"
	"strconv"
	"testing"
)

func TestHandoffArgumentValidation(t *testing.T) {
	for _, arg := range []string{"--handoff-from=0", "--handoff-from=invalid", "--handoff-from=" + strconv.Itoa(os.Getpid())} {
		if err := waitForHandoff([]string{arg}); err == nil {
			t.Fatal("accepted", arg)
		}
	}
	if err := waitForHandoff([]string{"--page=netcard"}); err != nil {
		t.Fatal(err)
	}
}

func TestElevationHandoffOnlyExitsAfterConsent(t *testing.T) {
	a := NewApp()
	attempts, quits := 0, 0
	accepted := false
	launch := func() error {
		attempts++
		if !accepted {
			return errors.New("UAC cancelled")
		}
		return nil
	}
	quit := func() { quits++ }
	if err := a.restartAsAdmin(launch, quit); err == nil || quits != 0 || a.elevating {
		t.Fatal("cancelled UAC closed the original app")
	}
	accepted = true
	if err := a.restartAsAdmin(launch, quit); err != nil {
		t.Fatal(err)
	}
	if err := a.restartAsAdmin(launch, quit); err == nil || attempts != 2 || quits != 1 {
		t.Fatal("duplicate relaunch", attempts, quits)
	}
}
