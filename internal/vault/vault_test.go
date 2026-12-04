package vault_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"elph/internal/vault"
)

func tempVaultPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "vault.json")
}

func TestVaultRoundTrip(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatalf("create: %v", err)
	}
	entry, err := v.Add(vault.VMEntry{
		Name: "prod", Host: "10.0.0.5", Port: 22, Username: "root",
		AuthMethod: vault.AuthPassword, Password: "s3cret",
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	reopened := vault.Open(path)
	if err := reopened.Unlock("master-A"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	entries := reopened.Entries()
	if len(entries) != 1 || entries[0].Password != "s3cret" || entries[0].ID != entry.ID {
		t.Fatalf("entries did not round-trip: %+v", entries)
	}
}

func TestVaultWrongPassword(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := vault.Open(path).Unlock("master-B"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("want ErrWrongPassword, got %v", err)
	}
}

func TestVaultEmptyOpens(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-C"); err != nil {
		t.Fatalf("create: %v", err)
	}
	reopened := vault.Open(path)
	if err := reopened.Unlock("master-C"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if len(reopened.Entries()) != 0 {
		t.Fatalf("an empty vault should list zero entries")
	}
}

func TestVaultDeletedEntryGone(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatalf("create: %v", err)
	}
	entry, err := v.Add(vault.VMEntry{
		Name: "prod", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword, Password: "pw",
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := v.Remove(entry.ID); err != nil {
		t.Fatalf("remove: %v", err)
	}
	reopened := vault.Open(path)
	if err := reopened.Unlock("master-A"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if len(reopened.Entries()) != 0 {
		t.Fatalf("a deleted entry should be absent after reopen")
	}
}

func TestVaultFileHasNoPlaintext(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := v.Add(vault.VMEntry{
		Name: "prod", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword, Password: "s3cret",
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if strings.Contains(string(data), "s3cret") {
		t.Fatalf("the vault file shows readable password text")
	}
}

func TestVaultCorruptFile(t *testing.T) {
	path := tempVaultPath(t)
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := vault.Open(path).Unlock("x"); !errors.Is(err, vault.ErrCorruptVault) {
		t.Fatalf("want ErrCorruptVault, got %v", err)
	}
}

func TestVaultLockedOperations(t *testing.T) {
	v := vault.Open(tempVaultPath(t))
	if _, err := v.Add(vault.VMEntry{Name: "n"}); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("add on a locked vault should fail with ErrLocked, got %v", err)
	}
}

func TestMoveToGroup(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatalf("create: %v", err)
	}
	entry, err := v.Add(vault.VMEntry{
		Name: "prod", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword, Password: "pw", Group: "prod",
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := v.MoveToGroup(entry.ID, "staging"); err != nil {
		t.Fatalf("move: %v", err)
	}
	reopened := vault.Open(path)
	if err := reopened.Unlock("master-A"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	entries := reopened.Entries()
	if len(entries) != 1 || entries[0].Group != "staging" {
		t.Fatalf("the group change did not persist: %+v", entries)
	}
	if err := reopened.MoveToGroup(entry.ID, ""); err != nil {
		t.Fatalf("move to ungrouped: %v", err)
	}
	if reopened.Entries()[0].Group != "" {
		t.Fatalf("an empty group should move the VM to ungrouped")
	}
	if err := reopened.MoveToGroup("missing", "x"); err == nil {
		t.Fatalf("moving an unknown entry should fail")
	}
}

func TestGroupsOrder(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, group := range []string{"beta", "alpha", "beta", ""} {
		if _, err := v.Add(vault.VMEntry{
			Name: "vm-" + group, Host: "h", Port: 22, Username: "u",
			AuthMethod: vault.AuthPassword, Password: "pw", Group: group,
		}); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	groups := v.Groups()
	if len(groups) != 2 || groups[0] != "beta" || groups[1] != "alpha" {
		t.Fatalf("groups should be unique and first-seen ordered, got %v", groups)
	}
}

func TestGroupTrimmed(t *testing.T) {
	e := vault.VMEntry{Name: "n", Host: "h", Username: "u", AuthMethod: vault.AuthKey, Group: "  ops  "}
	e.Normalize()
	if e.Group != "ops" {
		t.Fatalf("group should be trimmed, got %q", e.Group)
	}
}

func TestGroupLifecycle(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("master-A"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := v.AddGroup("ops"); err != nil {
		t.Fatalf("add group: %v", err)
	}
	if err := v.AddGroup("   "); err == nil {
		t.Fatalf("a blank group name should be rejected")
	}
	entry, err := v.Add(vault.VMEntry{
		Name: "db", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword, Password: "pw", Group: "ops",
	})
	if err != nil {
		t.Fatalf("add entry: %v", err)
	}
	if err := v.RenameGroup("ops", "production"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	reopened := vault.Open(path)
	if err := reopened.Unlock("master-A"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	groups := reopened.Groups()
	if len(groups) != 1 || groups[0] != "production" {
		t.Fatalf("rename should persist the new group, got %v", groups)
	}
	entries := reopened.Entries()
	if len(entries) != 1 || entries[0].Group != "production" {
		t.Fatalf("rename should move its entries, got %+v", entries)
	}
	if err := reopened.DeleteGroup("production"); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	if len(reopened.Groups()) != 0 {
		t.Fatalf("the deleted group should be gone")
	}
	if got := reopened.Entries()[0].Group; got != "" {
		t.Fatalf("deleting a group should leave its VMs ungrouped, got %q", got)
	}
	if len(reopened.Entries()) != 1 {
		t.Fatalf("deleting a group must not delete its VMs")
	}
	if pw, ok := reopened.Password(entry.ID); !ok || pw != "pw" {
		t.Fatalf("the credential should survive a group delete")
	}
}

func TestGroupRenameCollision(t *testing.T) {
	v := vault.Open(tempVaultPath(t))
	if err := v.Create("master-A"); err != nil {
		t.Fatal(err)
	}
	if err := v.AddGroup("a"); err != nil {
		t.Fatal(err)
	}
	if err := v.AddGroup("b"); err != nil {
		t.Fatal(err)
	}
	if err := v.RenameGroup("a", "B"); err == nil {
		t.Fatalf("renaming onto an existing group should fail")
	}
	if err := v.RenameGroup("missing", "c"); err == nil {
		t.Fatalf("renaming an unknown group should fail")
	}
}

func TestChangeMasterPassword(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("old-pass"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Add(vault.VMEntry{
		Name: "prod", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword, Password: "s3cret", Group: "ops",
	}); err != nil {
		t.Fatal(err)
	}
	if err := v.AddGroup("ops"); err != nil {
		t.Fatal(err)
	}

	if err := v.ChangeMasterPassword("wrong-old", "new-pass"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("a wrong old password should be rejected, got %v", err)
	}
	if err := v.ChangeMasterPassword("old-pass", "  "); err == nil {
		t.Fatalf("a blank new password should be rejected")
	}
	if err := v.ChangeMasterPassword("old-pass", "new-pass"); err != nil {
		t.Fatalf("change: %v", err)
	}

	// The vault stays usable in memory and the entries survive the re-encryption.
	if len(v.Entries()) != 1 || v.Entries()[0].Password != "s3cret" {
		t.Fatalf("entries should survive a password change")
	}
	if err := vault.Open(path).Unlock("old-pass"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("the old password should no longer unlock the vault, got %v", err)
	}
	reopened := vault.Open(path)
	if err := reopened.Unlock("new-pass"); err != nil {
		t.Fatalf("the new password should unlock the vault: %v", err)
	}
	if reopened.Entries()[0].Password != "s3cret" {
		t.Fatalf("entries should be intact after reopening with the new password")
	}
	if len(reopened.Groups()) != 1 || reopened.Groups()[0] != "ops" {
		t.Fatalf("groups should survive a password change")
	}
}

func TestPasswordSpacesAreExact(t *testing.T) {
	path := tempVaultPath(t)
	v := vault.Open(path)
	if err := v.Create("old"); err != nil {
		t.Fatal(err)
	}
	if err := v.ChangeMasterPassword("old", "  pw  "); err != nil {
		t.Fatalf("change: %v", err)
	}
	if err := vault.Open(path).Unlock("pw"); !errors.Is(err, vault.ErrWrongPassword) {
		t.Fatalf("the trimmed password should not unlock, got %v", err)
	}
	if err := vault.Open(path).Unlock("  pw  "); err != nil {
		t.Fatalf("the exact password should unlock: %v", err)
	}
}

func TestChangeMasterPasswordRequiresUnlock(t *testing.T) {
	v := vault.Open(tempVaultPath(t))
	if err := v.Create("old"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if err := v.ChangeMasterPassword("old", "new"); !errors.Is(err, vault.ErrLocked) {
		t.Fatalf("a locked vault cannot change its password, got %v", err)
	}
}

func TestGroupsNeverNil(t *testing.T) {
	v := vault.Open(tempVaultPath(t))
	if err := v.Create("master-A"); err != nil {
		t.Fatal(err)
	}
	groups := v.Groups()
	if groups == nil {
		t.Fatalf("an empty vault should return an empty slice, not nil")
	}
	encoded, err := json.Marshal(groups)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != "[]" {
		t.Fatalf("groups should marshal to [], got %s", encoded)
	}
}

func TestEntriesNeverNil(t *testing.T) {
	v := vault.Open(tempVaultPath(t))
	if err := v.Create("master-A"); err != nil {
		t.Fatal(err)
	}
	entries := v.Entries()
	if entries == nil {
		t.Fatalf("an empty vault should return an empty slice, not nil")
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != "[]" {
		t.Fatalf("entries should marshal to [], got %s", encoded)
	}
}
