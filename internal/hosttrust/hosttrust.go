package hosttrust

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type State int

const (
	Unknown State = iota
	Trusted
)

// HostField formats a host for known-hosts: a bare hostname for the default port, and
// `[host]:port` otherwise.
func HostField(host string, port int) string {
	if port == 22 {
		return host
	}
	return fmt.Sprintf("[%s]:%d", host, port)
}

func Resolve(host string, port int, systemKnownHostsPath, appStorePath string) State {
	if ContainsHost(host, port, readFile(systemKnownHostsPath)) {
		return Trusted
	}
	if ContainsHost(host, port, readFile(appStorePath)) {
		return Trusted
	}
	return Unknown
}

func readFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func ContainsHost(host string, port int, text string) bool {
	field := HostField(host, port)
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		candidate := fields[0]
		if candidate == field {
			return true
		}
		if isHashed(candidate) && hashedMatches(candidate, field) {
			return true
		}
	}
	return false
}

func isHashed(field string) bool {
	return strings.HasPrefix(field, "|1|") && strings.Count(field, "|") >= 3
}

func hashedMatches(field, hostField string) bool {
	parts := strings.Split(field, "|")
	if len(parts) < 4 || parts[1] != "1" {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected := parts[3]
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte(hostField))
	actual := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return strings.HasSuffix(actual, expected)
}

// ParseKeyScan turns `ssh-keyscan` output into host-key lines, dropping comments and blanks.
func ParseKeyScan(output string) []string {
	var lines []string
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		lines = append(lines, strings.Join(fields[1:], " "))
	}
	return lines
}

type Store struct {
	Path string
}

func (s Store) Ensure() error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(s.Path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

func (s Store) Contents() string {
	return readFile(s.Path)
}

// Append records confirmed keys for a host. Each host field keeps its own lines: the same key
// stored under another host does not suppress this host's line. Within one host field a key
// replaces any existing key of the same type, so a rotated key supersedes the stale one. The
// store is rewritten atomically, keeping lines it did not write.
func (s Store) Append(hostKeys []string, host string, port int) error {
	if err := s.Ensure(); err != nil {
		return err
	}
	field := HostField(host, port)
	lines := []string{}
	for _, line := range strings.Split(s.Contents(), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	// recordAt maps a line index to its host field and key, so a replacement stays in place.
	recordAt := map[int]struct{ field, key string }{}
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 3 || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		recordAt[i] = struct{ field, key string }{fields[0], strings.Join(fields[1:], " ")}
	}

	changed := false
	for _, raw := range hostKeys {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		keyType := strings.Fields(key)[0]
		duplicate := false
		replaced := false
		for i, rec := range recordAt {
			if rec.field != field {
				continue
			}
			if rec.key == key {
				duplicate = true
				break
			}
			if strings.Fields(rec.key)[0] == keyType {
				lines[i] = field + " " + key
				recordAt[i] = struct{ field, key string }{field, key}
				replaced = true
				break
			}
		}
		if duplicate {
			continue
		}
		if !replaced {
			lines = append(lines, field+" "+key)
			recordAt[len(lines)-1] = struct{ field, key string }{field, key}
		}
		changed = true
	}
	if !changed {
		return nil
	}

	var out strings.Builder
	for _, line := range lines {
		out.WriteString(line)
		out.WriteByte('\n')
	}

	dir := filepath.Dir(s.Path)
	tmp, err := os.CreateTemp(dir, ".known_hosts-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(out.String()); err != nil {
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
	return os.Rename(tmpName, s.Path)
}
