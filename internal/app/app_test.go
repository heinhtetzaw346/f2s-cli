package app

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code = Run(context.Background(), args, &out, &errBuf, "test-version")
	return code, out.String(), errBuf.String()
}

func TestRunHelp(t *testing.T) {
	code, stdout, stderr := run(t, "--help")
	if code != ExitOK {
		t.Fatalf("code = %d, want %d (stderr: %s)", code, ExitOK, stderr)
	}
	if !strings.Contains(stdout, "Usage:") || !strings.Contains(stdout, "f2s") {
		t.Errorf("help output missing usage: %q", stdout)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
}

func TestRunVersion(t *testing.T) {
	code, stdout, stderr := run(t, "--version")
	if code != ExitOK {
		t.Fatalf("code = %d, want %d", code, ExitOK)
	}
	if stdout != "f2s test-version\n" {
		t.Errorf("stdout = %q", stdout)
	}
	if stderr != "" {
		t.Errorf("unexpected stderr: %q", stderr)
	}
}

func TestRunUsageError(t *testing.T) {
	code, stdout, stderr := run(t, "--bogus")
	if code != ExitUsage {
		t.Errorf("code = %d, want %d", code, ExitUsage)
	}
	if stdout != "" {
		t.Errorf("unexpected stdout: %q", stdout)
	}
	if !strings.Contains(stderr, "unknown flag --bogus") || !strings.Contains(stderr, "f2s --help") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestRunUnimplementedModes(t *testing.T) {
	for _, args := range [][]string{
		{"-d", "magnet:x"},
		{"--vlc", "magnet:x"},
		{"--keep", "magnet:x"},
		{"--seed", "magnet:x"},
		{"--resolver", "https://example.com/resolve", "magnet:x"},
		{"search", "title"},
		{},
	} {
		code, _, stderr := run(t, args...)
		if code != ExitError {
			t.Errorf("args %q: code = %d, want %d", args, code, ExitError)
		}
		if !strings.Contains(stderr, "not implemented yet") {
			t.Errorf("args %q: stderr = %q, want not-implemented message", args, stderr)
		}
	}
}
