package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// writeLegacyVault writes a vault file whose payload is a bare entry array, the shape an earlier
// version stored. Building it here needs the unexported KDF and sealing helpers, which is why
// this test lives in the vault package rather than the external test package.
func writeLegacyVault(t *testing.T, path, password string, entries []VMEntry) {
	t.Helper()
	salt, err := randomBytes(16)
	if err != nil {
		t.Fatal(err)
	}
	kdf := defaultKDFParams()
	key := deriveKey(password, salt, kdf)
	verification, err := seal(key, verificationMarker)
	if err != nil {
		t.Fatal(err)
	}
	plaintext, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	payloadBytes, err := seal(key, plaintext)
	if err != nil {
		t.Fatal(err)
	}
	file := fileFormat{
		Version:      1,
		Salt:         salt,
		KDF:          kdf,
		Verification: verification,
		Payload:      payloadBytes,
	}
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyBareArrayPayloadOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.json")
	writeLegacyVault(t, path, "master-A", []VMEntry{{
		ID: "legacy-1", Name: "old", Host: "h", Port: 22, Username: "u",
		AuthMethod: AuthPassword, Password: "pw",
	}})

	v := Open(path)
	if err := v.Unlock("master-A"); err != nil {
		t.Fatalf("a legacy bare-array payload should unlock: %v", err)
	}
	entries := v.Entries()
	if len(entries) != 1 || entries[0].Name != "old" || entries[0].Password != "pw" {
		t.Fatalf("the legacy entry should load: %+v", entries)
	}
}

// TestCurrentPayloadWithGroupsAndNoEntries guards the decode shape: a current payload whose
// entries are empty but whose groups are set must keep the groups.
func TestCurrentPayloadWithGroupsAndNoEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.json")
	v := Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatal(err)
	}
	if err := v.AddGroup("ops"); err != nil {
		t.Fatal(err)
	}
	reopened := Open(path)
	if err := reopened.Unlock("master-A"); err != nil {
		t.Fatal(err)
	}
	groups := reopened.Groups()
	if len(groups) != 1 || groups[0] != "ops" {
		t.Fatalf("a vault with groups and no entries should keep its groups, got %v", groups)
	}
}
