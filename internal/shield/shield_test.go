package shield

import (
	"fmt"
	"testing"
	"time"
)

func TestBlocksAfterMaxThenExpires(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := New(func() time.Time { return now })
	var got string
	m.OnBlock = func(ip string, _ time.Time) { got = ip }
	for i := 0; i < DefaultMax-1; i++ {
		m.RecordFailure("9.9.9.9", "x")
	}
	if m.Blocked("9.9.9.9") {
		t.Fatal("blocked too early")
	}
	m.RecordFailure("9.9.9.9", "x")
	if !m.Blocked("9.9.9.9") || got != "9.9.9.9" {
		t.Fatal("not blocked at the limit")
	}
	if m.Blocked("8.8.8.8") {
		t.Fatal("other address blocked")
	}
	now = now.Add(DefaultBlock)
	if m.Blocked("9.9.9.9") {
		t.Fatal("block did not end")
	}
}

func TestOldFailuresAgeOut(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := New(func() time.Time { return now })
	for i := 0; i < DefaultMax*3; i++ {
		m.RecordFailure("9.9.9.9", "x")
		now = now.Add(DefaultWindow / time.Duration(DefaultMax-2))
	}
	if m.Blocked("9.9.9.9") {
		t.Fatal("slow failures should not block")
	}
}

func TestIPv6GroupedAndLoopbackAndExemptNeverBlocked(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m := New(func() time.Time { return now })
	m.Exempt = func(ip string) bool { return ip == "5.5.5.5" }
	for i := 0; i < DefaultMax; i++ {
		m.RecordFailure(fmt.Sprintf("2001:db8::%x", i+1), "x")
		m.RecordFailure("127.0.0.1", "x")
		m.RecordFailure("5.5.5.5", "x")
	}
	if !m.Blocked("2001:db8::ffff") {
		t.Fatal("a /64 should count as one address")
	}
	if m.Blocked("127.0.0.1") || m.Blocked("5.5.5.5") {
		t.Fatal("loopback or exempt address blocked")
	}
}
