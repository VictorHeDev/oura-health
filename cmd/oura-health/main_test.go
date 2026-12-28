package main

import (
	"strings"
	"testing"
)

func TestRunCommandUnknown(t *testing.T) {
	err := runCommand("syncx", nil)
	if err == nil || !strings.Contains(err.Error(), `unknown command "syncx"`) {
		t.Fatalf("runCommand() error = %v, want unknown command error", err)
	}
}
