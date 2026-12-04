package main

import "testing"

func TestCheckArgs(t *testing.T) {
	if err := checkArgs([]string{"dial", "+4800000000", "default"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"dial", "rm -rf /", "default"},
		{"dial", "+4800000000", "enabled"},
		{"dial", "+", "default"},
		{"answer", "/tmp/voicecall01"},
		{"answer", "/ril_0/voicecall01;id"},
		{"hangup", "/ril_0"},
		{"SendMessage", "hello"},
		{},
	} {
		if err := checkArgs(args); err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
}
