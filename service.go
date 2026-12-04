package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"elph/internal/hosttrust"
	"elph/internal/scan"
	"elph/internal/session"
	"elph/internal/vault"
)

// Paths holds the app's own files. Everything lives under Application Support; only the system
// known-hosts file is read from the operator's home directory.
type Paths struct {
	Vault        string
	Fingerprints string
	Passwords    string
	SystemKnown  string
}

// legacyDirName is the directory the app used before it was renamed. An install that predates
// the rename keeps its vault and fingerprint store there, so those files are carried over once.
const legacyDirName = "foo8arr"

func configBase() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.Getenv("HOME"), ".config")
	}
	return base
}

func appPaths() Paths {
	base := configBase()
	dir := filepath.Join(base, "elph")
	home, _ := os.UserHomeDir()
	return Paths{
		Vault:        filepath.Join(dir, "vault.json"),
		Fingerprints: filepath.Join(dir, "known_hosts"),
		Passwords:    filepath.Join(dir, "askpass"),
		SystemKnown:  filepath.Join(home, ".ssh", "known_hosts"),
	}
}

func migrateLegacyData(base string) error {
	dir := filepath.Join(base, "elph")
	marker := filepath.Join(dir, ".migrated")
	if _, err := os.Stat(marker); err == nil {
		return nil
	}
	legacy := filepath.Join(base, legacyDirName)
	source := filepath.Join(legacy, "vault.json")
	if _, err := os.Stat(source); err != nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := copyFile(source, filepath.Join(dir, "vault.json")); err != nil {
		return err
	}
	known := filepath.Join(legacy, "known_hosts")
	if _, err := os.Stat(known); err == nil {
		if err := copyFile(known, filepath.Join(dir, "known_hosts")); err != nil {
			return err
		}
	}
	return os.WriteFile(marker, []byte("migrated from "+legacyDirName+"\n"), 0o600)
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o600)
}

// Service is the Wails-bound backend. The UI calls only these methods.
type Service struct {
	paths    Paths
	vault    *vault.Vault
	planner  session.Planner
	store    hosttrust.Store
	ctx      context.Context
	emit     func(event string, data ...any)
	sessions map[string]*session.Process
	mu       sync.Mutex
}

func NewService() (*Service, error) {
	_ = migrateLegacyData(configBase())
	paths := appPaths()
	askpass, err := session.AskpassExecutablePath()
	if err != nil {
		return nil, err
	}
	return &Service{
		paths: paths,
		vault: vault.Open(paths.Vault),
		planner: session.Planner{
			SSHPath:              "/usr/bin/ssh",
			SystemKnownHostsPath: paths.SystemKnown,
			StorePath:            paths.Fingerprints,
			AskpassExecutable:    askpass,
			PasswordDir:          paths.Passwords,
		},
		store:    hosttrust.Store{Path: paths.Fingerprints},
		sessions: map[string]*session.Process{},
	}, nil
}

// SetContext stores the Wails context, which native dialogs need.
func (s *Service) SetContext(ctx context.Context) {
	s.ctx = ctx
}

// SetEmitter installs the Wails runtime event emitter used to stream terminal output.
func (s *Service) SetEmitter(emit func(event string, data ...any)) {
	s.emit = emit
}

// VaultStatus describes what the unlock screen should show.
type VaultStatus struct {
	Exists bool `json:"exists"`
}

// Status reports whether a vault file already exists, so the UI asks to create or unlock.
func (s *Service) Status() VaultStatus {
	return VaultStatus{Exists: s.vault.Exists()}
}

// Unlock creates the vault on first run or opens it with the master password. The KDF is
// deliberately expensive, so the UI calls this off its own render path.
func (s *Service) Unlock(password string) ([]vault.VMEntry, error) {
	if s.vault.Exists() {
		if err := s.vault.Unlock(password); err != nil {
			return nil, err
		}
	} else {
		if err := s.vault.Create(password); err != nil {
			return nil, err
		}
	}
	if err := s.store.Ensure(); err != nil {
		return nil, err
	}
	return s.vault.Entries(), nil
}

// Lock drops the key and entries from memory.
func (s *Service) Lock() {
	s.vault.Lock()
}

// SaveEntry adds a new VM or updates an existing one. A blank ID means a new entry.
func (s *Service) SaveEntry(entry vault.VMEntry) (vault.VMEntry, error) {
	if entry.ID == "" {
		return s.vault.Add(entry)
	}
	return s.vault.Update(entry)
}

// DeleteEntry removes a VM and its credential.
func (s *Service) DeleteEntry(id string) error {
	return s.vault.Remove(id)
}

func (s *Service) ChangeMasterPassword(oldPassword, newPassword string) error {
	return s.vault.ChangeMasterPassword(oldPassword, newPassword)
}

func (s *Service) Groups() ([]string, error) {
	if !s.vault.Unlocked() {
		return nil, vault.ErrLocked
	}
	groups := s.vault.Groups()
	if groups == nil {
		groups = []string{}
	}
	return groups, nil
}

func (s *Service) AddGroup(name string) error {
	return s.vault.AddGroup(name)
}

func (s *Service) RenameGroup(oldName, newName string) error {
	return s.vault.RenameGroup(oldName, newName)
}

func (s *Service) DeleteGroup(name string) error {
	return s.vault.DeleteGroup(name)
}

func (s *Service) MoveEntryToGroup(id, group string) error {
	return s.vault.MoveToGroup(id, group)
}

func (s *Service) ChooseKeyFile() (string, error) {
	if s.ctx == nil {
		return "", errors.New("the app is not ready")
	}
	home, _ := os.UserHomeDir()
	start := filepath.Join(home, ".ssh")
	if _, err := os.Stat(start); err != nil {
		start = home
	}
	path, err := runtime.OpenFileDialog(s.ctx, runtime.OpenDialogOptions{
		Title:                "Choose an SSH key file",
		DefaultDirectory:     start,
		ShowHiddenFiles:      true,
		CanCreateDirectories: false,
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

// PasswordFor returns a VM's password for the copy button. The askpass handoff reads the same
// vault value, so there is one source for a VM's password.
func (s *Service) PasswordFor(id string) (string, error) {
	password, ok := s.vault.Password(id)
	if !ok {
		return "", vault.ErrEntryNotFound
	}
	return password, nil
}

type ConnectResult struct {
	SessionID    string   `json:"sessionId,omitempty"`
	NeedsPrompt  bool     `json:"needsPrompt"`
	Host         string   `json:"host,omitempty"`
	Port         int      `json:"port,omitempty"`
	Fingerprints []string `json:"fingerprints,omitempty"`
}

func (s *Service) Connect(id string) (ConnectResult, error) {
	entry, ok := s.entry(id)
	if !ok {
		return ConnectResult{}, vault.ErrEntryNotFound
	}

	if hosttrust.Resolve(entry.Host, entry.Port, s.paths.SystemKnown, s.paths.Fingerprints) == hosttrust.Unknown {
		keys, err := scan.Scan(entry.Host, entry.Port)
		if err != nil {
			return ConnectResult{}, err
		}
		return ConnectResult{
			NeedsPrompt:  true,
			Host:         entry.Host,
			Port:         entry.Port,
			Fingerprints: keys,
		}, nil
	}
	return s.startSession(entry)
}

func (s *Service) ConfirmFingerprint(id string, hostKeys []string) (ConnectResult, error) {
	entry, ok := s.entry(id)
	if !ok {
		return ConnectResult{}, vault.ErrEntryNotFound
	}
	if err := s.store.Append(hostKeys, entry.Host, entry.Port); err != nil {
		return ConnectResult{}, err
	}
	return s.startSession(entry)
}

func (s *Service) startSession(entry vault.VMEntry) (ConnectResult, error) {
	plan, err := s.planner.Build(entry, entry.Password)
	if err != nil {
		return ConnectResult{}, err
	}
	id := uuid.NewString()
	proc, err := session.Start(plan, func(data []byte) {
		if s.emit != nil {
			s.emit("terminal:"+id, string(data))
		}
	}, func(code int) {
		if s.emit != nil {
			s.emit("session-exit:"+id, code)
		}
		s.mu.Lock()
		delete(s.sessions, id)
		s.mu.Unlock()
	})
	if err != nil {
		return ConnectResult{}, fmt.Errorf("could not start ssh: %w", err)
	}
	s.mu.Lock()
	s.sessions[id] = proc
	s.mu.Unlock()
	return ConnectResult{SessionID: id}, nil
}

func (s *Service) WriteTerminal(sessionID, data string) error {
	s.mu.Lock()
	proc := s.sessions[sessionID]
	s.mu.Unlock()
	if proc == nil {
		return errors.New("the session is not running")
	}
	return proc.Write([]byte(data))
}

func (s *Service) ResizeTerminal(sessionID string, cols, rows int) error {
	s.mu.Lock()
	proc := s.sessions[sessionID]
	s.mu.Unlock()
	if proc == nil {
		return errors.New("the session is not running")
	}
	return proc.Resize(cols, rows)
}

func (s *Service) CloseSession(sessionID string) {
	s.mu.Lock()
	proc := s.sessions[sessionID]
	delete(s.sessions, sessionID)
	s.mu.Unlock()
	if proc != nil {
		proc.Terminate()
	}
}

func (s *Service) CloseAllSessions() {
	s.mu.Lock()
	procs := s.sessions
	s.sessions = map[string]*session.Process{}
	s.mu.Unlock()
	for _, proc := range procs {
		proc.Terminate()
	}
}

func (s *Service) entry(id string) (vault.VMEntry, bool) {
	for _, e := range s.vault.Entries() {
		if e.ID == id {
			return e, true
		}
	}
	return vault.VMEntry{}, false
}

func (s *Service) ServerInfo(id string) (session.ServerInfo, error) {
	entry, ok := s.entry(id)
	if !ok {
		return session.ServerInfo{}, vault.ErrEntryNotFound
	}
	plan, err := s.planner.RemotePlan(entry, entry.Password, session.InfoScript)
	if err != nil {
		return session.ServerInfo{}, err
	}
	output, err := session.RunRemote(plan, 20*time.Second)
	if err != nil {
		return session.ServerInfo{}, fmt.Errorf("probe failed: %w", err)
	}
	return session.ParseServerInfo(output), nil
}

func (s *Service) ServerStats(id string) (session.LiveStats, error) {
	entry, ok := s.entry(id)
	if !ok {
		return session.LiveStats{}, vault.ErrEntryNotFound
	}
	plan, err := s.planner.RemotePlan(entry, entry.Password, session.StatsScript)
	if err != nil {
		return session.LiveStats{}, err
	}
	output, err := session.RunRemote(plan, 15*time.Second)
	if err != nil {
		return session.LiveStats{}, fmt.Errorf("stats failed: %w", err)
	}
	return session.ParseLiveStats(output), nil
}

func (s *Service) SweepPasswordFiles() {
	_ = session.ClearPasswordFiles(s.paths.Passwords)
}
