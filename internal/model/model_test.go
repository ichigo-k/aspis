package model

import (
	"testing"
	"time"
)

func TestRolePermissions(t *testing.T) {
	if RoleUser.Can(PermSudo) || RoleUser.Can(PermMembers) || RoleUser.Can(PermDashboard) {
		t.Fatal("user must not have admin permissions")
	}
	if !RoleUser.Can(PermShell) {
		t.Fatal("user must have a shell")
	}
	for _, p := range []Permission{PermShell, PermSudo, PermDashboard, PermShield, PermMembers, PermSettings} {
		if !RoleAdmin.Can(p) {
			t.Fatalf("admin missing %s", p)
		}
	}
	if Role("root").Can(PermShell) {
		t.Fatal("unknown role must be denied")
	}
}

func TestParseRole(t *testing.T) {
	for in, want := range map[string]Role{"": RoleUser, "USER": RoleUser, "admin": RoleAdmin} {
		got, err := ParseRole(in)
		if err != nil || got != want {
			t.Fatalf("ParseRole(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseRole("superuser"); err == nil {
		t.Fatal("expected error")
	}
}

func TestMemberExpired(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Minute), now.Add(time.Minute)
	if (Member{}).Expired(now) {
		t.Fatal("no expiry must never expire")
	}
	if !(Member{ExpiresAt: &past}).Expired(now) || (Member{ExpiresAt: &future}).Expired(now) {
		t.Fatal("expiry comparison wrong")
	}
}
