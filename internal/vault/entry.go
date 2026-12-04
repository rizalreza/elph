package vault

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type AuthMethod string

const (
	AuthPassword AuthMethod = "password"
	AuthKey      AuthMethod = "key"
)

// VMEntry is one VM's stored credentials. The password is only ever held decrypted in memory
// while the vault is unlocked.
type VMEntry struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Host       string     `json:"host"`
	Port       int        `json:"port"`
	Username   string     `json:"username"`
	AuthMethod AuthMethod `json:"authMethod"`
	Password   string     `json:"password,omitempty"`
	KeyPath    string     `json:"keyPath,omitempty"`
	Group      string     `json:"group,omitempty"`
}

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

func missing(field string) *ValidationError {
	return &ValidationError{Field: field, Message: "is required"}
}

func (e VMEntry) Validate() error {
	if strings.TrimSpace(e.Name) == "" {
		return missing("name")
	}
	if strings.TrimSpace(e.Host) == "" {
		return missing("host")
	}
	if strings.TrimSpace(e.Username) == "" {
		return missing("username")
	}
	if e.Port < 1 || e.Port > 65535 {
		return &ValidationError{Field: "port", Message: fmt.Sprintf("%d is outside 1-65535", e.Port)}
	}
	switch e.AuthMethod {
	case AuthPassword:
		if e.Password == "" {
			return &ValidationError{Field: "password", Message: "is required for password authentication"}
		}
	case AuthKey:
		// The operator picks the key themselves; nothing is inferred from ssh's defaults.
		if strings.TrimSpace(e.KeyPath) == "" {
			return &ValidationError{Field: "keyPath", Message: "is required for key authentication"}
		}
	default:
		return &ValidationError{Field: "authMethod", Message: "must be password or key"}
	}
	return nil
}

func (e *VMEntry) Normalize() {
	e.Name = strings.TrimSpace(e.Name)
	e.Host = strings.TrimSpace(e.Host)
	e.Username = strings.TrimSpace(e.Username)
	e.KeyPath = strings.TrimSpace(e.KeyPath)
	e.Group = strings.TrimSpace(e.Group)
	if e.Port == 0 {
		e.Port = 22
	}
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
}

var (
	ErrEntryNotFound = errors.New("the entry does not exist")
	ErrLocked        = errors.New("the vault is locked")
	ErrWrongPassword = errors.New("wrong master password")
	ErrCorruptVault  = errors.New("the vault file is corrupt")
)
