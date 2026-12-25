package ui

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// ErrSelectionCanceled is returned when the user aborts a picker or input
// ends before a selection is made.
var ErrSelectionCanceled = errors.New("selection canceled")

// Picker asks the user to choose one of a list of items. It shells out to fzf
// when available and otherwise falls back to a numbered stdin prompt.
type Picker struct {
	In       io.Reader
	Out      io.Writer
	Err      io.Writer
	LookPath func(string) (string, error)
}

// Pick returns the zero-based index of the chosen item.
func (p Picker) Pick(ctx context.Context, items []string) (int, error) {
	if len(items) == 0 {
		return -1, errors.New("no items to pick")
	}

	lookPath := p.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if path, err := lookPath("fzf"); err == nil {
		return p.pickFzf(ctx, path, items)
	}
	return p.pickNumbered(ctx, items)
}

func (p Picker) pickFzf(ctx context.Context, path string, items []string) (int, error) {
	cmd := exec.CommandContext(ctx, path, "--reverse", "--prompt=f2s> ")
	cmd.Stdin = strings.NewReader(strings.Join(items, "\n") + "\n")

	var out bytes.Buffer
	cmd.Stdout = &out
	if p.Err != nil {
		cmd.Stderr = p.Err
	} else {
		cmd.Stderr = os.Stderr
	}

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 130) {
			return -1, ErrSelectionCanceled
		}
		return -1, fmt.Errorf("fzf: %w", err)
	}

	selected := strings.TrimRight(out.String(), "\r\n")
	for i, item := range items {
		if item == selected {
			return i, nil
		}
	}
	return -1, ErrSelectionCanceled
}

func (p Picker) pickNumbered(ctx context.Context, items []string) (int, error) {
	in := p.In
	if in == nil {
		in = os.Stdin
	}
	out := p.Out
	if out == nil {
		out = os.Stdout
	}

	for i, item := range items {
		fmt.Fprintf(out, "%3d) %s\n", i+1, item)
	}

	reader := bufio.NewReader(in)
	for {
		if err := ctx.Err(); err != nil {
			return -1, err
		}
		fmt.Fprintf(out, "Select [1-%d]: ", len(items))

		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			if errors.Is(err, io.EOF) {
				return -1, ErrSelectionCanceled
			}
			return -1, err
		}

		n, convErr := strconv.Atoi(strings.TrimSpace(line))
		if convErr == nil && n >= 1 && n <= len(items) {
			return n - 1, nil
		}
		fmt.Fprintln(out, "invalid selection")
	}
}

// PromptLine prints prompt to out, reads one line from in, and returns it
// trimmed. An empty line or EOF is an error.
func PromptLine(in io.Reader, out io.Writer, prompt string) (string, error) {
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stderr
	}

	fmt.Fprint(out, prompt)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		if errors.Is(err, io.EOF) {
			return "", errors.New("no input")
		}
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "", errors.New("empty input")
	}
	return line, nil
}
