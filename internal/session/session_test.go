package session_test

import (
	"os"
	"path/filepath"
	"testing"

	"elph/internal/session"
	"elph/internal/vault"
)

func testPlanner(t *testing.T) session.Planner {
	t.Helper()
	dir := t.TempDir()
	return session.Planner{
		SSHPath:              "/usr/bin/ssh",
		SystemKnownHostsPath: "/system/known_hosts",
		StorePath:            "/app/store",
		AskpassExecutable:    "/app/elph",
		PasswordDir:          filepath.Join(dir, "askpass"),
	}
}

func argValue(args []string, prefix string) string {
	for _, a := range args {
		if len(a) >= len(prefix) && a[:len(prefix)] == prefix {
			return a[len(prefix):]
		}
	}
	return ""
}

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func TestPasswordPlan(t *testing.T) {
	p := testPlanner(t)
	entry := vault.VMEntry{ID: "1", Name: "p", Host: "10.0.0.1", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword, Password: "x"}
	plan, err := p.Build(entry, "x")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if plan.Env["SSH_ASKPASS"] != "/app/elph" || plan.Env["SSH_ASKPASS_REQUIRE"] != "force" {
		t.Fatalf("password plan should name the helper and force askpass: %+v", plan.Env)
	}
	if plan.Env[session.AskpassFileKey] != plan.PasswordFile || plan.PasswordFile == "" {
		t.Fatalf("password plan should pass the password file path: %+v", plan)
	}
	if plan.Args[len(plan.Args)-1] != "10.0.0.1" {
		t.Fatalf("host should be the last argument: %v", plan.Args)
	}
	if got := argValue(plan.Args, "UserKnownHostsFile="); got != "/app/store /system/known_hosts" {
		t.Fatalf("known-hosts setting should name the app store first: %q", got)
	}
	if !hasArg(plan.Args, "StrictHostKeyChecking=yes") {
		t.Fatalf("session should run strict host checking")
	}
}

func TestPasswordFileByteForByte(t *testing.T) {
	p := testPlanner(t)
	password := "pa ss\nword"
	entry := vault.VMEntry{ID: "1", Name: "p", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword}
	plan, err := p.Build(entry, password)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := session.ReadPasswordFile(plan.Env)
	if !ok || got != password {
		t.Fatalf("helper should return the password byte for byte, got %q", got)
	}
	info, err := os.Stat(plan.PasswordFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("password file should be 0600, got %v", info.Mode().Perm())
	}
}

func TestPasswordFileMissingOrEmpty(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent")
	if _, ok := session.ReadPasswordFile(map[string]string{session.AskpassFileKey: missing}); ok {
		t.Fatalf("a missing file should yield no password")
	}
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := session.ReadPasswordFile(map[string]string{session.AskpassFileKey: empty}); ok {
		t.Fatalf("an empty file should yield no password")
	}
	if _, ok := session.ReadPasswordFile(map[string]string{}); ok {
		t.Fatalf("an unset variable should yield no password")
	}
}

func TestKeyPlan(t *testing.T) {
	p := testPlanner(t)
	entry := vault.VMEntry{ID: "2", Name: "k", Host: "10.0.0.2", Port: 22, Username: "u",
		AuthMethod: vault.AuthKey, KeyPath: "/keys/id_ed25519"}
	plan, err := p.Build(entry, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Env) != 0 {
		t.Fatalf("a key plan should carry no askpass environment: %+v", plan.Env)
	}
	if !hasArg(plan.Args, "-i") || !hasArg(plan.Args, "/keys/id_ed25519") ||
		!hasArg(plan.Args, "IdentitiesOnly=yes") {
		t.Fatalf("a key plan should pass the identity file: %v", plan.Args)
	}
}

// Entries stored before a key path became required still connect: an empty path leaves key
// selection to ssh rather than failing.
func TestKeyPlanEmptyPathUsesDefaults(t *testing.T) {
	p := testPlanner(t)
	entry := vault.VMEntry{ID: "3", Name: "k", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthKey}
	plan, err := p.Build(entry, "")
	if err != nil {
		t.Fatal(err)
	}
	if hasArg(plan.Args, "-i") {
		t.Fatalf("an empty key path should leave key selection to ssh: %v", plan.Args)
	}
}
