package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type fileFormat struct {
	Version      int       `json:"version"`
	Salt         []byte    `json:"salt"`
	KDF          KDFParams `json:"kdf"`
	Verification []byte    `json:"verification"`
	Payload      []byte    `json:"payload"`
}

var verificationMarker = []byte("vm-vault-verification-v1")

type Vault struct {
	mu           sync.Mutex
	path         string
	key          []byte
	salt         []byte
	kdf          KDFParams
	verification []byte
	entries      []VMEntry
	groups       []string
}

func Open(path string) *Vault {
	return &Vault{path: path}
}

func (v *Vault) Exists() bool {
	_, err := os.Stat(v.path)
	return err == nil
}

func (v *Vault) Create(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if strings.TrimSpace(password) == "" {
		return errors.New("the master password cannot be empty")
	}
	salt, err := randomBytes(16)
	if err != nil {
		return err
	}
	kdf := defaultKDFParams()
	key := deriveKey(password, salt, kdf)
	verification, err := seal(key, verificationMarker)
	if err != nil {
		return err
	}
	v.key = key
	v.salt = salt
	v.kdf = kdf
	v.verification = verification
	v.entries = nil
	v.groups = nil
	return v.saveLocked()
}

func (v *Vault) Unlock(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	file, err := v.loadFileLocked()
	if err != nil {
		return err
	}
	key := deriveKey(password, file.Salt, file.KDF)
	if !v.verifyKeyLocked(key, file.Verification) {
		return ErrWrongPassword
	}
	plaintext, err := open(key, file.Payload)
	if err != nil {
		return ErrCorruptVault
	}
	payload := decodePayload(plaintext)
	v.key = key
	v.salt = file.Salt
	v.kdf = file.KDF
	v.verification = file.Verification
	v.entries = payload.Entries
	v.groups = payload.Groups
	return nil
}

func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.key = nil
	v.salt = nil
	v.verification = nil
	v.entries = nil
	v.groups = nil
}

// ChangeMasterPassword re-encrypts the vault under a new master password. The old password must
// unlock the vault first, so a typo in the new password cannot lock the operator out. A new salt
// is generated, so the same password would still yield a different key.
func (v *Vault) ChangeMasterPassword(oldPassword, newPassword string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	// Whitespace-only counts as empty, but the exact string is what gets derived.
	if strings.TrimSpace(newPassword) == "" {
		return errors.New("the new master password cannot be empty")
	}

	// Verify the old password against the stored salt, independent of the in-memory key.
	file, err := v.loadFileLocked()
	if err != nil {
		return err
	}
	if !v.verifyKeyLocked(deriveKey(oldPassword, file.Salt, file.KDF), file.Verification) {
		return ErrWrongPassword
	}

	salt, err := randomBytes(16)
	if err != nil {
		return err
	}
	kdf := defaultKDFParams()
	key := deriveKey(newPassword, salt, kdf)
	verification, err := seal(key, verificationMarker)
	if err != nil {
		return err
	}

	previous := struct {
		key          []byte
		salt         []byte
		kdf          KDFParams
		verification []byte
	}{v.key, v.salt, v.kdf, v.verification}

	v.key = key
	v.salt = salt
	v.kdf = kdf
	v.verification = verification
	if err := v.saveLocked(); err != nil {
		v.key = previous.key
		v.salt = previous.salt
		v.kdf = previous.kdf
		v.verification = previous.verification
		return err
	}
	return nil
}

// verifyKeyLocked opens the verification blob with the candidate key. The marker is a fixed
// value sealed at vault creation, so a wrong password is rejected without touching the payload.
func (v *Vault) verifyKeyLocked(key, verification []byte) bool {
	marker, err := open(key, verification)
	return err == nil && constantTimeEqual(marker, verificationMarker)
}

func (v *Vault) loadFileLocked() (fileFormat, error) {
	data, err := os.ReadFile(v.path)
	if err != nil {
		return fileFormat{}, err
	}
	var file fileFormat
	if err := json.Unmarshal(data, &file); err != nil {
		return fileFormat{}, ErrCorruptVault
	}
	if err := file.KDF.validate(); err != nil {
		return fileFormat{}, ErrCorruptVault
	}
	return file, nil
}

func (v *Vault) Unlocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.key != nil
}

func (v *Vault) Entries() []VMEntry {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make([]VMEntry, len(v.entries))
	copy(out, v.entries)
	return out
}

func (v *Vault) Add(entry VMEntry) (VMEntry, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return entry, ErrLocked
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return entry, err
	}
	v.entries = append(v.entries, entry)
	if err := v.saveLocked(); err != nil {
		v.entries = v.entries[:len(v.entries)-1]
		return entry, err
	}
	return entry, nil
}

func (v *Vault) Update(entry VMEntry) (VMEntry, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return entry, ErrLocked
	}
	entry.Normalize()
	if err := entry.Validate(); err != nil {
		return entry, err
	}
	index := -1
	for i := range v.entries {
		if v.entries[i].ID == entry.ID {
			index = i
			break
		}
	}
	if index < 0 {
		return entry, ErrEntryNotFound
	}
	previous := v.entries[index]
	v.entries[index] = entry
	if err := v.saveLocked(); err != nil {
		v.entries[index] = previous
		return entry, err
	}
	return entry, nil
}

func (v *Vault) Remove(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	previous := v.entries
	kept := v.entries[:0:0]
	for _, e := range v.entries {
		if e.ID != id {
			kept = append(kept, e)
		}
	}
	v.entries = kept
	if err := v.saveLocked(); err != nil {
		v.entries = previous
		return err
	}
	return nil
}

func (v *Vault) MoveToGroup(id, group string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	index := -1
	for i := range v.entries {
		if v.entries[i].ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return ErrEntryNotFound
	}
	previous := v.entries[index].Group
	v.entries[index].Group = strings.TrimSpace(group)
	if err := v.saveLocked(); err != nil {
		v.entries[index].Group = previous
		return err
	}
	return nil
}

type payload struct {
	Entries []VMEntry `json:"entries"`
	Groups  []string  `json:"groups,omitempty"`
}

func decodePayload(data []byte) payload {
	// A current payload is a JSON object. Detect it by the shape it decodes into, not by whether
	// it holds entries: a vault with groups but no entries decodes to an object whose Entries is
	// nil, and treating that as legacy would silently drop the groups.
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err == nil {
		if _, ok := probe["entries"]; ok {
			var current payload
			if err := json.Unmarshal(data, &current); err == nil {
				return current
			}
		}
	}
	var legacy []VMEntry
	if err := json.Unmarshal(data, &legacy); err == nil {
		return payload{Entries: legacy}
	}
	return payload{}
}

func (v *Vault) AddGroup(name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("the group name cannot be empty")
	}
	for _, g := range v.groups {
		if strings.EqualFold(g, name) {
			return nil
		}
	}
	v.groups = append(v.groups, name)
	if err := v.saveLocked(); err != nil {
		v.groups = v.groups[:len(v.groups)-1]
		return err
	}
	return nil
}

func (v *Vault) RenameGroup(oldName, newName string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("the group name cannot be empty")
	}
	index := -1
	for i, g := range v.groups {
		if g == oldName {
			index = i
			break
		}
	}
	if index < 0 {
		return errors.New("the group does not exist")
	}
	if oldName == newName {
		return nil
	}
	for _, g := range v.groups {
		if g != oldName && strings.EqualFold(g, newName) {
			return errors.New("a group with that name already exists")
		}
	}
	previousGroups := append([]string(nil), v.groups...)
	previousEntries := append([]VMEntry(nil), v.entries...)
	v.groups[index] = newName
	for i := range v.entries {
		if v.entries[i].Group == oldName {
			v.entries[i].Group = newName
		}
	}
	if err := v.saveLocked(); err != nil {
		v.groups = previousGroups
		v.entries = previousEntries
		return err
	}
	return nil
}

func (v *Vault) DeleteGroup(name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	index := -1
	for i, g := range v.groups {
		if g == name {
			index = i
			break
		}
	}
	if index < 0 {
		return errors.New("the group does not exist")
	}
	previousGroups := append([]string(nil), v.groups...)
	previousEntries := append([]VMEntry(nil), v.entries...)
	v.groups = append(v.groups[:index], v.groups[index+1:]...)
	for i := range v.entries {
		if v.entries[i].Group == name {
			v.entries[i].Group = ""
		}
	}
	if err := v.saveLocked(); err != nil {
		v.groups = previousGroups
		v.entries = previousEntries
		return err
	}
	return nil
}

func (v *Vault) Groups() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	// Start from an empty slice, not nil: a nil slice marshals to JSON null, which the UI
	// would have to guard against on every use.
	out := make([]string, 0, len(v.groups))
	out = append(out, v.groups...)
	seen := map[string]bool{}
	for _, g := range out {
		seen[strings.ToLower(g)] = true
	}
	for _, e := range v.entries {
		if e.Group == "" || seen[strings.ToLower(e.Group)] {
			continue
		}
		seen[strings.ToLower(e.Group)] = true
		out = append(out, e.Group)
	}
	return out
}

func (v *Vault) Password(id string) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, e := range v.entries {
		if e.ID == id {
			return e.Password, true
		}
	}
	return "", false
}

// saveLocked writes atomically: a sibling temp file is renamed over the vault, so an
// interrupted save leaves the previous vault intact.
func (v *Vault) saveLocked() error {
	if v.key == nil {
		return ErrLocked
	}
	plaintext, err := json.Marshal(payload{Entries: v.entries, Groups: v.groups})
	if err != nil {
		return err
	}
	payload, err := seal(v.key, plaintext)
	if err != nil {
		return err
	}
	file := fileFormat{
		Version:      1,
		Salt:         v.salt,
		KDF:          v.kdf,
		Verification: v.verification,
		Payload:      payload,
	}
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(v.path), ".vault-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpName, v.path)
}
