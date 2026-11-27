package model

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"7d": 7 * 24 * time.Hour, "2w": 14 * 24 * time.Hour, "30m": 30 * time.Minute,
		"1d12h": 36 * time.Hour, "24h": 24 * time.Hour,
	}
	for in, want := range cases {
		got, err := ParseDuration(in)
		if err != nil || got != want {
			t.Errorf("%s: got %v %v want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "d", "-1d", "abc", "0s"} {
		if _, err := ParseDuration(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}
