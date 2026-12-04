package scan

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"elph/internal/hosttrust"
)

func Scan(host string, port int) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "/usr/bin/ssh-keyscan",
		"-T", "10", "-p", strconv.Itoa(port), host)
	// Keep ssh-keyscan's own message: a closed port reports "Broken pipe" and a filtered port
	// reports nothing, which tells the operator which failure they hit.
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("ssh-keyscan timed out for %s:%d", host, port)
		}
		detail := summarizeStderr(stderr.String())
		if detail == "" {
			detail = "no response; the port may be filtered"
		}
		return nil, fmt.Errorf("ssh-keyscan failed for %s:%d (%s): %w", host, port, detail, err)
	}
	keys := hosttrust.ParseKeyScan(string(out))
	if len(keys) == 0 {
		return nil, fmt.Errorf("ssh-keyscan returned no keys for %s:%d", host, port)
	}
	return keys, nil
}

// summarizeStderr reduces ssh-keyscan's chatter to one line. A closed port repeats the same
// message per connection attempt, so duplicates carry no extra information.
func summarizeStderr(text string) string {
	seen := map[string]bool{}
	var lines []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, line)
	}
	return strings.Join(lines, "; ")
}
