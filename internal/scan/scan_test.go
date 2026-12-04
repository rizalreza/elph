package scan_test

import (
	"strings"
	"testing"

	"elph/internal/scan"
)

func TestScanClosedPort(t *testing.T) {
	// A port nothing listens on. The local host is reachable, so the connection is refused
	// rather than filtered, which is the "Broken pipe" case.
	keys, err := scan.Scan("127.0.0.1", 1)
	if err == nil {
		t.Fatalf("scanning a closed port should fail, got %v keys", len(keys))
	}
	message := err.Error()
	if !strings.Contains(message, "127.0.0.1:1") {
		t.Fatalf("the error should name host:port, got %q", message)
	}
	if strings.Contains(message, "timed out") {
		t.Fatalf("a refused port should not be reported as a timeout: %q", message)
	}
	// ssh-keyscan repeats its message per connection attempt; the app reports it exactly once.
	// Asserting exactly one catches both repetition and a regression that drops the detail.
	if strings.Count(message, "Broken pipe") != 1 {
		t.Fatalf("the stderr detail should be reported exactly once: %q", message)
	}
}

func TestScanEmptyHost(t *testing.T) {
	if _, err := scan.Scan("", 22); err == nil {
		t.Fatalf("scanning an empty host should fail")
	}
}
