package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func postRead(t *testing.T, repo, harness, session, call, tool string, input, response any) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"session_id": session, "cwd": repo, "tool_name": tool, "tool_use_id": call,
		"tool_input": input, "tool_response": response,
	})
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if rc := runCLI([]string{"hook", harness, "PostToolUse"}, bytes.NewReader(payload), &stdout, &stderr); rc != 0 || stderr.Len() != 0 {
		t.Fatalf("hook returned %d: %s %s", rc, stdout.String(), stderr.String())
	}
}

func TestReadOverlapAcrossSessionsAndFileVersions(t *testing.T) {
	_, repo := setupTestEnv(t)
	path := filepath.Join(repo, "src", "auth.py")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("abc\ndef\nghi\n")
	// First session covers lines 1 and 2, then repeats line 2.
	for _, id := range []string{"first", "first"} {
		postRead(t, repo, "codex", "private-session", id, "Bash", map[string]string{"command": "cd src && sed -n '1,2p' auth.py"}, "abc\ndef\n")
	}
	postRead(t, repo, "codex", "private-session", "again", "Bash", map[string]string{"command": "sed -n '2p' src/auth.py"}, "def\n")
	// A second session reads lines 2 and 3. Only line 2 overlaps.
	postRead(t, repo, "claude", "private-session", "first", "Read", map[string]any{"file_path": path, "offset": 2, "limit": 2},
		map[string]any{"file": map[string]any{"content": "def\nghi", "startLine": 2}})
	// Even though the first two lines match, the whole file changed.
	write("abc\ndef\njkl\n")
	postRead(t, repo, "codex", "last", "new", "Bash", map[string]string{"command": "head -n 2 src/auth.py"}, "abc\ndef\n")
	report, err := repoReads(repo)
	if err != nil {
		t.Fatal(err)
	}
	want := readStats{Reads: 4, CrossReads: 1, Bytes: 28, WithinBytes: 4, CrossBytes: 4}
	if report.Sessions != 3 || report.readStats != want || len(report.Files) != 1 || report.Files[0] != (fileStats{"src/auth.py", want}) {
		t.Fatalf("%+v", report)
	}
	data, err := os.ReadFile(readLog(repo))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"private-session", "sed -n", "abc\\ndef", repo} {
		if bytes.Contains(data, []byte(s)) {
			t.Fatalf("unexpected %q in metrics", s)
		}
	}
}

func TestDisjointRangesAndUnverifiedOutput(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	outside := filepath.Join(tmp, "outside")
	if err := os.WriteFile(outside, []byte("private\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	shell := func(id, command string, response any) {
		t.Helper()
		postRead(t, repo, "codex", id, id, "Bash", map[string]string{"command": command}, response)
	}
	shell("outside", "cat link", "private\n")
	shell("failed", "cat src/auth.py", map[string]any{"exit_code": 1, "stdout": "def verify(x):\n    return x > 0\n"})
	shell("mismatch", "cat src/auth.py", "def verify(x):\n")
	shell("unknown", "cat src/auth.py", "def verify(x):\n    return x > 0\n")
	shell("fake", "echo cat src/auth.py", "def verify(x):\n    return x > 0\n")
	shell("one", "head -1 src/auth.py", "def verify(x):\n")
	shell("two", "tail -n 1 src/auth.py", "    return x > 0\n")
	report, err := repoReads(repo)
	if err != nil {
		t.Fatal(err)
	}
	if report.Sessions != 2 || report.readStats != (readStats{Reads: 2, Bytes: 32}) {
		t.Fatalf("%+v", report)
	}
	other, err := repoReads(tmp)
	if err != nil || other.Reads != 0 {
		t.Fatalf("other workspace: %+v err=%v", other, err)
	}
}

func TestReadReportCLI(t *testing.T) {
	_, repo := setupTestEnv(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(repo, "src")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})
	var stdout, stderr bytes.Buffer
	for _, id := range []string{"1", "2", "3"} {
		postRead(t, repo, "codex", id, id, "Bash", map[string]string{"command": "cat src/auth.py"}, "def verify(x):\n    return x > 0\n")
	}
	if rc := runCLI([]string{"rereads", "--json"}, strings.NewReader(""), &stdout, &stderr); rc != 0 {
		t.Fatal(stderr.String())
	}
	var report readReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.CrossReads != 2 || report.CrossBytes != 64 || report.Bytes != 96 {
		t.Fatal(stdout.String())
	}
}
