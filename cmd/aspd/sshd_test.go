package main

import (
	"strings"
	"testing"
)

func TestDropInText(t *testing.T) {
	got, err := dropInText("/var/lib/aspd/ca/user_ca.pub", "/usr/local/bin/aspd", "/var/lib/aspd")
	if err != nil || !strings.Contains(got, "TrustedUserCAKeys \"/var/lib/aspd/ca/user_ca.pub\"\n") {
		t.Fatalf("got %q", got)
	}
}

func TestIncludeDetection(t *testing.T) {
	yes := "Port 22\nInclude /etc/ssh/sshd_config.d/*.conf\n"
	no := "Port 22\n#Include /etc/ssh/sshd_config.d/*.conf\n"
	if !includeRe.MatchString(yes) || includeRe.MatchString(no) {
		t.Fatal("Include detection wrong")
	}
}

func TestSetupSSHDRejectsBadArgs(t *testing.T) {
	if err := runSetupSSHD(nil, []string{"--bogus"}); err == nil {
		t.Fatal("accepted a bad flag")
	}
}
