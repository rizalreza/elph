package hosttrust_test

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"elph/internal/hosttrust"
)

func TestPlainHostTrusted(t *testing.T) {
	if !hosttrust.ContainsHost("10.0.0.5", 22, "10.0.0.5 ssh-ed25519 AAAAC3Nza") {
		t.Fatalf("a plain host entry should resolve as trusted")
	}
}

func TestPortedEntryMatchesOnlyItsPort(t *testing.T) {
	text := "[vm.example]:2222 ssh-rsa AAAAB3Nza"
	if !hosttrust.ContainsHost("vm.example", 2222, text) {
		t.Fatalf("a non-default-port VM should match its [host]:port entry")
	}
	if hosttrust.ContainsHost("vm.example", 22, text) {
		t.Fatalf("the same VM on port 22 should not match the ported entry")
	}
}

func TestHashedEntryTrusted(t *testing.T) {
	salt := []byte("0123456789abcdef")
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte("hashed.example"))
	field := "|1|" + base64.StdEncoding.EncodeToString(salt) + "|" +
		base64.StdEncoding.EncodeToString(mac.Sum(nil))
	text := field + " ssh-ed25519 AAAAC3Nza"
	if !hosttrust.ContainsHost("hashed.example", 22, text) {
		t.Fatalf("a hashed known-hosts entry should resolve as trusted")
	}
	if hosttrust.ContainsHost("other.example", 22, text) {
		t.Fatalf("a different host should not match the hashed entry")
	}
}

func TestHashedPortedEntry(t *testing.T) {
	salt := []byte("abcdef0123456789")
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte("[ported.example]:2222"))
	field := "|1|" + base64.StdEncoding.EncodeToString(salt) + "|" +
		base64.StdEncoding.EncodeToString(mac.Sum(nil))
	text := field + " ssh-rsa AAAAB3Nza"
	if !hosttrust.ContainsHost("ported.example", 2222, text) {
		t.Fatalf("a hashed [host]:port entry should match")
	}
	if hosttrust.ContainsHost("ported.example", 22, text) {
		t.Fatalf("a hashed [host]:port entry should not match port 22")
	}
}

func TestResolveReadsBothFiles(t *testing.T) {
	dir := t.TempDir()
	system := filepath.Join(dir, "system_known_hosts")
	store := filepath.Join(dir, "app_known_hosts")
	if err := os.WriteFile(system, []byte("sys.example ssh-ed25519 AAAA\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, []byte("app.example ssh-ed25519 BBBB\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hosttrust.Resolve("sys.example", 22, system, store) != hosttrust.Trusted {
		t.Fatalf("a host in the system file should resolve as trusted")
	}
	if hosttrust.Resolve("app.example", 22, system, store) != hosttrust.Trusted {
		t.Fatalf("a host in the app store should resolve as trusted")
	}
	if hosttrust.Resolve("new.example", 22, system, store) != hosttrust.Unknown {
		t.Fatalf("an unknown host should resolve as untrusted")
	}
}

func TestStoreCreated0600(t *testing.T) {
	store := hosttrust.Store{Path: filepath.Join(t.TempDir(), "known_hosts")}
	if err := store.Ensure(); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	info, err := os.Stat(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("store should be 0600, got %v", info.Mode().Perm())
	}
}

func TestStoreAppendAndDedupe(t *testing.T) {
	store := hosttrust.Store{Path: filepath.Join(t.TempDir(), "known_hosts")}
	keys := []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5", "ssh-rsa AAAAB3NzaC1yc2E"}
	if err := store.Append(keys, "vm.example", 22); err != nil {
		t.Fatalf("append: %v", err)
	}
	contents := store.Contents()
	if !strings.Contains(contents, "vm.example ssh-ed25519 AAAAC3NzaC1lZDI1NTE5") ||
		!strings.Contains(contents, "vm.example ssh-rsa AAAAB3NzaC1yc2E") {
		t.Fatalf("confirmed keys were not written: %q", contents)
	}
	if err := store.Append(keys, "vm.example", 22); err != nil {
		t.Fatalf("append again: %v", err)
	}
	if lines := strings.Count(strings.TrimSpace(store.Contents()), "\n") + 1; lines != 2 {
		t.Fatalf("re-confirming should not duplicate keys, got %d lines", lines)
	}
	if hosttrust.Resolve("vm.example", 22, "", store.Path) != hosttrust.Trusted {
		t.Fatalf("a host confirmed into the app store should resolve as trusted")
	}
}

// A shared key gets its own line under each host field, so a second host that presents the
// same key resolves as trusted instead of being re-prompted on every connect.
func TestStoreAppendSharedKeyPerHost(t *testing.T) {
	store := hosttrust.Store{Path: filepath.Join(t.TempDir(), "known_hosts")}
	if err := store.Append([]string{"ssh-ed25519 AAAAC3Nza"}, "a.example", 22); err != nil {
		t.Fatal(err)
	}
	if err := store.Append([]string{"ssh-ed25519 AAAAC3Nza"}, "b.example", 22); err != nil {
		t.Fatal(err)
	}
	contents := store.Contents()
	if !strings.Contains(contents, "a.example ssh-ed25519 AAAAC3Nza") ||
		!strings.Contains(contents, "b.example ssh-ed25519 AAAAC3Nza") {
		t.Fatalf("each host should keep its own line: %q", contents)
	}
	for _, host := range []string{"a.example", "b.example"} {
		if hosttrust.Resolve(host, 22, "", store.Path) != hosttrust.Trusted {
			t.Fatalf("%s should resolve as trusted", host)
		}
	}
}

// A rotated key of the same type replaces the stale one in place, so ssh accepts the host
// after a key rotation instead of matching the old line first.
func TestStoreAppendRotatedKeyReplacesStale(t *testing.T) {
	store := hosttrust.Store{Path: filepath.Join(t.TempDir(), "known_hosts")}
	if err := store.Append([]string{"ssh-ed25519 AAAAC3NzaOLD"}, "vm.example", 22); err != nil {
		t.Fatal(err)
	}
	if err := store.Append([]string{"ssh-ed25519 AAAAC3NzaNEW"}, "vm.example", 22); err != nil {
		t.Fatal(err)
	}
	contents := store.Contents()
	if strings.Contains(contents, "AAAAC3NzaOLD") {
		t.Fatalf("the stale key should be replaced: %q", contents)
	}
	if got := strings.Count(contents, "vm.example ssh-ed25519"); got != 1 {
		t.Fatalf("the host should keep one line per key type, got %d", got)
	}
	if !strings.Contains(contents, "vm.example ssh-ed25519 AAAAC3NzaNEW") {
		t.Fatalf("the rotated key should be stored: %q", contents)
	}
}

// Append rewrites the store atomically but keeps lines it did not write, such as comments and
// hashed entries for other hosts.
func TestStoreAppendKeepsUnrelatedLines(t *testing.T) {
	store := hosttrust.Store{Path: filepath.Join(t.TempDir(), "known_hosts")}
	initial := "# operator note\nother.example ssh-rsa AAAAB3Nza\n"
	if err := os.WriteFile(store.Path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Append([]string{"ssh-ed25519 AAAAC3Nza"}, "vm.example", 22); err != nil {
		t.Fatal(err)
	}
	contents := store.Contents()
	if !strings.Contains(contents, "# operator note") || !strings.Contains(contents, "other.example ssh-rsa AAAAB3Nza") {
		t.Fatalf("unrelated lines should be preserved: %q", contents)
	}
	if !strings.Contains(contents, "vm.example ssh-ed25519 AAAAC3Nza") {
		t.Fatalf("the new key should be written: %q", contents)
	}
}

func TestStoreAppendPorted(t *testing.T) {
	store := hosttrust.Store{Path: filepath.Join(t.TempDir(), "known_hosts")}
	if err := store.Append([]string{"ssh-ed25519 AAAAC3Nza"}, "vm.example", 2222); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(store.Contents(), "[vm.example]:2222 ssh-ed25519 AAAAC3Nza") {
		t.Fatalf("a ported host should be stored as [host]:port: %q", store.Contents())
	}
}

func TestParseKeyScan(t *testing.T) {
	output := "# vm.example:22 SSH-2.0-OpenSSH_9.0\n\nvm.example ssh-ed25519 AAAAC3NzaC1lZDI1NTE5\nvm.example ssh-rsa AAAAB3NzaC1yc2E\n"
	keys := hosttrust.ParseKeyScan(output)
	// ParseKeyScan strips the host field, leaving key type and material only.
	want := []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5", "ssh-rsa AAAAB3NzaC1yc2E"}
	if len(keys) != len(want) || keys[0] != want[0] || keys[1] != want[1] {
		t.Fatalf("keyscan lines should be %v, got %v", want, keys)
	}
}
