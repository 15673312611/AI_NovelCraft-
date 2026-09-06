package handler

import (
	"testing"
)

func TestSplitRoleNames(t *testing.T) {
	roles := splitRoleNames("ADMIN, USER, admin, vip, , ")
	if len(roles) != 3 {
		t.Fatalf("expected 3 unique roles, got %d: %v", len(roles), roles)
	}
	if roles[0] != "ADMIN" || roles[1] != "USER" || roles[2] != "VIP" {
		t.Fatalf("unexpected roles: %v", roles)
	}
}

func TestPrimaryRoleFromCSV(t *testing.T) {
	if role := primaryRoleFromCSV("USER, ADMIN"); role != "ADMIN" {
		t.Fatalf("expected ADMIN to take precedence, got %s", role)
	}
	if role := primaryRoleFromCSV("VIP, EDITOR"); role != "VIP" {
		t.Fatalf("expected VIP, got %s", role)
	}
	if role := primaryRoleFromCSV(""); role != "USER" {
		t.Fatalf("expected default USER, got %s", role)
	}
}
