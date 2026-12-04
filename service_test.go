package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateLegacyData(t *testing.T) {
	base := t.TempDir()
	writeTestFile(t, filepath.Join(base, "foo8arr", "vault.json"), "old-vault")
	writeTestFile(t, filepath.Join(base, "foo8arr", "known_hosts"), "old-keys")

	if err := migrateLegacyData(base); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(base, "elph", "vault.json"))
	if err != nil || string(data) != "old-vault" {
		t.Fatalf("the vault should be copied, got %q (%v)", data, err)
	}
	keys, err := os.ReadFile(filepath.Join(base, "elph", "known_hosts"))
	if err != nil || string(keys) != "old-keys" {
		t.Fatalf("the fingerprint store should be copied, got %q (%v)", keys, err)
	}
	if _, err := os.Stat(filepath.Join(base, "elph", ".migrated")); err != nil {
		t.Fatalf("a marker should record the migration: %v", err)
	}
	// The legacy files are copied, not moved, so the old directory stays intact.
	for _, name := range []string{"vault.json", "known_hosts"} {
		if _, err := os.Stat(filepath.Join(base, "foo8arr", name)); err != nil {
			t.Fatalf("the legacy %s should remain: %v", name, err)
		}
	}

	// After migration the new vault is authoritative; the legacy file must not be copied again.
	writeTestFile(t, filepath.Join(base, "elph", "vault.json"), "new-vault")
	if err := migrateLegacyData(base); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	data, _ = os.ReadFile(filepath.Join(base, "elph", "vault.json"))
	if string(data) != "new-vault" {
		t.Fatalf("a second run must not overwrite the current vault, got %q", data)
	}
}

func TestMigrateLegacyDataWithoutLegacy(t *testing.T) {
	base := t.TempDir()
	if err := migrateLegacyData(base); err != nil {
		t.Fatalf("migrating with nothing to adopt should succeed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "elph", ".migrated")); err == nil {
		t.Fatalf("no marker should be written when there was nothing to migrate")
	}
}
