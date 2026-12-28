package main

import (
	"testing"
	"time"
)

func TestSetTimeZone(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	if err := setTimeZone("Asia/Tokyo"); err != nil {
		t.Fatal(err)
	}
	// This decides in which day a click is counted.
	if got := time.Unix(1798470000, 0).Format("MST"); got != "JST" {
		t.Errorf("zone is %s", got)
	}
	if err := setTimeZone("Europe/Pariss"); err == nil {
		t.Error("made-up zone accepted")
	}
	for _, tz := range []string{"", "Etc/UTC", ":/etc/localtime"} {
		if err := setTimeZone(tz); err != nil {
			t.Error(tz, err)
		}
	}
}
