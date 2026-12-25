package player

import (
	"reflect"
	"testing"
)

func TestArgsMPV(t *testing.T) {
	name, args, err := Args(MPV, "http://127.0.0.1:1234/stream")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	if name != MPV {
		t.Errorf("name = %q, want %q", name, MPV)
	}
	want := []string{"--force-seekable=yes", "--cache=yes", "http://127.0.0.1:1234/stream"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q, want %q", args, want)
	}
}

func TestArgsVLC(t *testing.T) {
	name, args, err := Args(VLC, "http://127.0.0.1:1234/stream")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}
	if name != VLC {
		t.Errorf("name = %q, want %q", name, VLC)
	}
	want := []string{"--play-and-exit", "http://127.0.0.1:1234/stream"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q, want %q", args, want)
	}
}

func TestArgsUnsupportedPlayer(t *testing.T) {
	if _, _, err := Args("mplayer", "http://example.com/stream"); err == nil {
		t.Error("expected error for unsupported player")
	}
}
