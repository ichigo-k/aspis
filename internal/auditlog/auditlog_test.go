package auditlog

import (
	"bytes"
	"strings"
	"testing"
)

func TestLogRedactsSecrets(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf)
	err := l.Log(Event{Type: TypeSettings, Actor: "owner", Detail: map[string]string{
		"provider": "resend", "api_key": "re_live_123", "smtp_password": "hunter2", "invite_code": "abc",
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, leak := range []string{"re_live_123", "hunter2", "abc\""} {
		if strings.Contains(out, leak) {
			t.Fatalf("secret leaked: %s in %s", leak, out)
		}
	}
	evs, err := Read(&buf, nil)
	if err != nil || len(evs) != 1 || evs[0].Detail["provider"] != "resend" || evs[0].Time.IsZero() {
		t.Fatalf("round trip failed: %+v %v", evs, err)
	}
}
