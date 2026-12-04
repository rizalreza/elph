package vault_test

import (
	"testing"

	"elph/internal/vault"
)

func validationError(t *testing.T, entry vault.VMEntry) *vault.ValidationError {
	t.Helper()
	err := entry.Validate()
	if err == nil {
		return nil
	}
	var ve *vault.ValidationError
	if !asValidationError(err, &ve) {
		t.Fatalf("unexpected error type: %v", err)
	}
	return ve
}

func asValidationError(err error, target **vault.ValidationError) bool {
	if ve, ok := err.(*vault.ValidationError); ok {
		*target = ve
		return true
	}
	return false
}

func TestEntryValid(t *testing.T) {
	e := vault.VMEntry{Name: "db", Host: "db.example", Port: 22, Username: "admin",
		AuthMethod: vault.AuthPassword, Password: "pw"}
	if err := e.Validate(); err != nil {
		t.Fatalf("a complete password entry should validate: %v", err)
	}
}

func TestEntryMissingHost(t *testing.T) {
	e := vault.VMEntry{Name: "db", Host: "", Port: 22, Username: "admin",
		AuthMethod: vault.AuthPassword, Password: "pw"}
	ve := validationError(t, e)
	if ve == nil || ve.Field != "host" {
		t.Fatalf("an empty host should be rejected naming host, got %v", ve)
	}
}

func TestEntryMissingUsername(t *testing.T) {
	e := vault.VMEntry{Name: "db", Host: "h", Port: 22, Username: "",
		AuthMethod: vault.AuthPassword, Password: "pw"}
	ve := validationError(t, e)
	if ve == nil || ve.Field != "username" {
		t.Fatalf("an empty username should be rejected naming username, got %v", ve)
	}
}

func TestEntryBadPort(t *testing.T) {
	for _, port := range []int{0, -1, 65536, 70000} {
		e := vault.VMEntry{Name: "db", Host: "h", Port: port, Username: "admin",
			AuthMethod: vault.AuthPassword, Password: "pw"}
		ve := validationError(t, e)
		if ve == nil || ve.Field != "port" {
			t.Fatalf("port %d should be rejected, got %v", port, ve)
		}
	}
}

func TestEntryMissingPassword(t *testing.T) {
	e := vault.VMEntry{Name: "db", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthPassword}
	ve := validationError(t, e)
	if ve == nil || ve.Field != "password" {
		t.Fatalf("a password VM without a password should be rejected, got %v", ve)
	}
}

func TestEntryKeyWithoutPathRejected(t *testing.T) {
	e := vault.VMEntry{Name: "k", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthKey, KeyPath: ""}
	ve := validationError(t, e)
	if ve == nil || ve.Field != "keyPath" {
		t.Fatalf("a key VM without a chosen key path should be rejected naming keyPath, got %v", ve)
	}
}

func TestEntryKeyWithPathValidates(t *testing.T) {
	e := vault.VMEntry{Name: "k", Host: "h", Port: 22, Username: "u",
		AuthMethod: vault.AuthKey, KeyPath: "/Users/me/.ssh/id_ed25519"}
	if err := e.Validate(); err != nil {
		t.Fatalf("a key VM with a key path should validate: %v", err)
	}
}

func TestEntryNormalize(t *testing.T) {
	e := vault.VMEntry{Name: "  prod  ", Host: " h ", Username: " u ", AuthMethod: vault.AuthKey}
	e.Normalize()
	if e.Name != "prod" || e.Host != "h" || e.Username != "u" {
		t.Fatalf("normalize did not trim fields: %+v", e)
	}
	if e.Port != 22 {
		t.Fatalf("normalize should default the port to 22, got %d", e.Port)
	}
	if e.ID == "" {
		t.Fatalf("normalize should assign an ID")
	}
}
