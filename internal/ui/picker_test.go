package ui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noFzf(string) (string, error) { return "", errors.New("not found") }

func TestPickerNumbered(t *testing.T) {
	var out bytes.Buffer
	p := Picker{
		In:       strings.NewReader("0\n2\n"),
		Out:      &out,
		LookPath: noFzf,
	}
	idx, err := p.Pick(context.Background(), []string{"first", "second"})
	if err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if idx != 1 {
		t.Errorf("idx = %d, want 1", idx)
	}
	if !strings.Contains(out.String(), "invalid selection") {
		t.Errorf("output missing retry message: %q", out.String())
	}
	if !strings.Contains(out.String(), "1) first") || !strings.Contains(out.String(), "2) second") {
		t.Errorf("output missing numbered list: %q", out.String())
	}
}

func TestPickerNumberedCancel(t *testing.T) {
	p := Picker{
		In:       strings.NewReader(""),
		Out:      io.Discard,
		LookPath: noFzf,
	}
	_, err := p.Pick(context.Background(), []string{"first", "second"})
	if !errors.Is(err, ErrSelectionCanceled) {
		t.Errorf("err = %v, want ErrSelectionCanceled", err)
	}
}

func TestPickerEmpty(t *testing.T) {
	p := Picker{LookPath: noFzf}
	if _, err := p.Pick(context.Background(), nil); err == nil {
		t.Error("expected error for empty item list")
	}
}

func writeFakeFzf(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fzf")
	script := "#!/bin/sh\n" + body
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake fzf: %v", err)
	}
	return path
}

func TestPickerFzf(t *testing.T) {
	script := writeFakeFzf(t, "cat >/dev/null\necho \"second\"\n")
	p := Picker{
		Err:      io.Discard,
		LookPath: func(string) (string, error) { return script, nil },
	}
	idx, err := p.Pick(context.Background(), []string{"first", "second"})
	if err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if idx != 1 {
		t.Errorf("idx = %d, want 1", idx)
	}
}

func TestPickerFzfCanceled(t *testing.T) {
	script := writeFakeFzf(t, "exit 130\n")
	p := Picker{
		Err:      io.Discard,
		LookPath: func(string) (string, error) { return script, nil },
	}
	_, err := p.Pick(context.Background(), []string{"first", "second"})
	if !errors.Is(err, ErrSelectionCanceled) {
		t.Errorf("err = %v, want ErrSelectionCanceled", err)
	}
}

func TestPromptLine(t *testing.T) {
	var out bytes.Buffer
	got, err := PromptLine(strings.NewReader("  one piece \n"), &out, "Search: ")
	if err != nil {
		t.Fatalf("PromptLine: %v", err)
	}
	if got != "one piece" {
		t.Errorf("got = %q, want one piece", got)
	}
	if out.String() != "Search: " {
		t.Errorf("prompt = %q", out.String())
	}

	if _, err := PromptLine(strings.NewReader(""), io.Discard, "Search: "); err == nil {
		t.Error("expected error on EOF")
	}
	if _, err := PromptLine(strings.NewReader("\n"), io.Discard, "Search: "); err == nil {
		t.Error("expected error on empty input")
	}
}
