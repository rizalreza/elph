package session

import (
	"os"
	"path/filepath"
	"strings"
)

// passwordFilePrefix names handoff files so the startup sweep can find and remove them. Writer
// and sweeper share the constant, so a renamed prefix never strands a password file.
const passwordFilePrefix = "askpass-"

func WritePasswordFile(dir, password string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, passwordFilePrefix+"*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return "", err
	}
	if _, err := f.WriteString(password); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

func ReadPasswordFromOS() (string, bool) {
	path, ok := os.LookupEnv(AskpassFileKey)
	if !ok || path == "" {
		return "", false
	}
	return ReadPasswordFile(map[string]string{AskpassFileKey: path})
}

func IsAskpass() bool {
	path, ok := os.LookupEnv(AskpassFileKey)
	return ok && path != ""
}

func ReadPasswordFile(env map[string]string) (string, bool) {
	path := env[AskpassFileKey]
	if path == "" {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return "", false
	}
	return string(data), true
}

func RemovePasswordFile(path string) {
	if path != "" {
		os.Remove(path)
	}
}

// ClearPasswordFiles removes every leftover password file in the handoff directory. Sessions
// remove their own files, but a session killed with the app can leave one behind; the app
// sweeps the directory at startup, before any session exists, so a stale password never
// outlives the run that wrote it.
func ClearPasswordFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), passwordFilePrefix) {
			os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
	return nil
}

func AskpassExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Abs(exe)
}
