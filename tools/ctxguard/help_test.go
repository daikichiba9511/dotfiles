package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpDoesNotRunCommands(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	// A real target makes an accidental handoff, extension, or unlock observable.
	var stdout, stderr bytes.Buffer
	event := map[string]any{"session_id": "sample", "cwd": repo}
	if rc := runCodexHook("SessionStart", event, &stdout, &stderr); rc != 0 {
		t.Fatal(stderr.String())
	}
	path := SessionPath("codex", "sample")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(tmp, "test-ran")
	for _, args := range [][]string{
		{"handoff", "--session", "codex:sample", "--lock", "--help"},
		{"unlock", "--session", "codex:sample", "-h"},
		{"extend", "--session", "codex:sample", "--help"},
		{"allow-history", "--session", "codex:sample", "--help"},
		{"job", "test", "out", "--session", "codex:sample", "--help"},
		{"check", "--dry-run", "--test-cmd", "touch " + marker, "--help"},
	} {
		stdout.Reset()
		stderr.Reset()
		if rc := runCLI(args, strings.NewReader(""), &stdout, &stderr); rc != 0 || stdout.Len() == 0 || stderr.Len() != 0 {
			t.Fatalf("%v returned %d: %s", args, rc, stderr.String())
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("%v changed the session: %v", args, err)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("test command ran: %v", err)
	}
}

func TestHelpTopicsAndExitCodes(t *testing.T) {
	setupTestEnv(t)
	help := func(want int, args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if rc := runCLI(args, strings.NewReader(""), &stdout, &stderr); rc != want {
			t.Fatalf("%v returned %d: %s", args, rc, stderr.String())
		}
		if want == 0 && (stdout.Len() == 0 || stderr.Len() != 0) {
			t.Fatalf("%v: unexpected help streams", args)
		}
		if want != 0 && (stdout.Len() != 0 || stderr.Len() == 0) {
			t.Fatalf("%v: expected diagnostic", args)
		}
		return stdout.String()
	}
	index := help(0, "help")
	if help(0, "--help") != index || help(0, "-h") != index {
		t.Fatal("top-level help differs")
	}
	for _, cmd := range strings.Fields("status rereads handoff resume check job extend unlock allow-history hook statusline-tap") {
		detail := help(0, "help", cmd)
		if detail == index || detail != help(0, cmd, "--help") || detail != help(0, cmd, "-h") {
			t.Errorf("inconsistent help for %s", cmd)
		}
	}
	help(2, "help", "missing")
	help(2, "missing", "--help")
}
