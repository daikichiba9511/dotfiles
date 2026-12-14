package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Offsets are half-open byte intervals in the exact file version, not token estimates.
type readRange struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
}

type readEvent struct {
	At      time.Time   `json:"at"`
	Session string      `json:"session"`
	Call    string      `json:"call,omitempty"`
	Reads   []readRange `json:"reads"`
}

func readLog(root string) string {
	return filepath.Join(GetStateDir(), "reads", fmt.Sprintf("%x.jsonl", sha256.Sum256([]byte(root))))
}

type readRequest struct {
	path         string
	first, count int // 1-based line numbers, negative first counts from EOF, zero count means through EOF
}

var (
	commandBreak = regexp.MustCompile(";|&&|\n")
	sedPrint     = regexp.MustCompile(`^([1-9][0-9]{0,8})(,([1-9][0-9]{0,8}|\$))?p$`)
	lineCount    = regexp.MustCompile(`^-?([1-9][0-9]{0,8})$`)
)

// Only literal commands are recognized. Never evaluate expressions from a hook.
func shellReads(cwd, command string) []readRequest {
	if strings.ContainsAny(command, "<`") || strings.Contains(command, "$(") {
		return nil
	}
	var requests []readRequest
	for _, part := range commandBreak.Split(command, -1) {
		fields := strings.Fields(part)
		if len(fields) < 2 {
			continue
		}
		for i, s := range fields {
			if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
				fields[i] = s[1 : len(s)-1]
			}
		}
		args := fields[1:]
		first, count := 1, 0
		switch filepath.Base(fields[0]) {
		case "cd":
			if len(args) != 1 || strings.ContainsAny(args[0], "$~") {
				return requests
			}
			cwd = readPath(cwd, args[0])
			continue
		case "cat":
		case "head", "tail":
			count = 10
			if args[0] == "-n" {
				args = args[1:]
			}
			if len(args) > 1 {
				m := lineCount.FindStringSubmatch(args[0])
				if m == nil {
					continue
				}
				count, _ = strconv.Atoi(m[1])
				args = args[1:]
			}
			if filepath.Base(fields[0]) == "tail" {
				first = -count
			}
		case "sed":
			if len(args) != 3 || args[0] != "-n" {
				continue
			}
			m := sedPrint.FindStringSubmatch(args[1])
			if m == nil {
				continue
			}
			first, _ = strconv.Atoi(m[1])
			switch m[3] {
			case "":
				count = 1
			case "$":
			default:
				end, _ := strconv.Atoi(m[3])
				count = max(1, end-first+1)
			}
			args = args[2:]
		default:
			continue
		}
		for _, name := range args {
			if name == "--" {
				continue
			}
			if strings.HasPrefix(name, "-") || strings.ContainsAny(name, "|>&$*?'\"") {
				break
			}
			requests = append(requests, readRequest{readPath(cwd, name), first, count})
		}
	}
	return requests
}

func readPath(cwd, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(cwd, name)
}

func readRequests(cwd string, ev NormalizedEvent) ([]readRequest, string) {
	resp, _ := ev.ToolResponse.(map[string]any)
	if resp == nil {
		resp = ev.ToolOutput
	}
	if getInt(ev.ToolOutput, "exit_code") != 0 || getInt(resp, "exit_code") != 0 || getInt(resp, "exitCode") != 0 || getBool(resp, "is_error") || getString(resp, "error") != "" {
		return nil, ""
	}
	switch strings.ToLower(ev.ToolName) {
	case "read":
		file := getMap(resp, "file")
		content, _ := file["content"].(string)
		if content == "" {
			return nil, ""
		}
		start := getInt(file, "startLine")
		if start == 0 {
			start = max(1, getInt(ev.ToolInput, "offset"))
		}
		lines := strings.Count(strings.TrimSuffix(content, "\n"), "\n") + 1
		return []readRequest{{readPath(cwd, getString(ev.ToolInput, "file_path")), start, lines}}, content
	case "bash", "shell", "exec_command":
		output, _ := ev.ToolResponse.(string)
		if output == "" {
			output, _ = resp["stdout"].(string)
		}
		if output == "" {
			output, _ = resp["output"].(string)
		}
		command := getString(ev.ToolInput, "command")
		if command == "" {
			command = getString(ev.ToolInput, "cmd")
		}
		if dir := getString(ev.ToolInput, "workdir"); dir != "" {
			cwd = readPath(cwd, dir)
		}
		if output != "" {
			return shellReads(cwd, command), output
		}
	}
	return nil, ""
}

func afterLines(data []byte, n int) int {
	pos := 0
	for ; n > 0; n-- {
		i := bytes.IndexByte(data[pos:], '\n')
		if i < 0 {
			return len(data)
		}
		pos += i + 1
	}
	return pos
}

func matchRead(root string, req readRequest, output string) (readRange, int) {
	path := resolveRealPath(req.path)
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == ".git" || strings.HasPrefix(rel, ".git/") {
		return readRange{}, 0
	}
	// Bound extra hook I/O and skip devices, FIFOs and large datasets.
	const maxSize = 2 << 20
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return readRange{}, 0
	}
	f, err := os.Open(path)
	if err != nil {
		return readRange{}, 0
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(data) > maxSize || bytes.IndexByte(data, 0) >= 0 {
		return readRange{}, 0
	}
	first := req.first
	if first < 0 {
		first = max(1, bytes.Count(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))+2+first)
	}
	start := afterLines(data, first-1)
	end := len(data)
	if req.count > 0 {
		end = start + afterLines(data[start:], req.count)
	}
	// Hook responses can omit a trailing newline. Reject truncated or changed ranges.
	want := strings.TrimSuffix(string(data[start:end]), "\n")
	if strings.TrimSpace(want) == "" {
		return readRange{}, 0
	}
	i := strings.Index(output, want)
	if i < 0 || (i > 0 && output[i-1] != '\n') || (i+len(want) < len(output) && output[i+len(want)] != '\n') {
		return readRange{}, 0
	}
	return readRange{rel, fmt.Sprintf("%x", sha256.Sum256(data)), start, end}, i + len(want)
}

func recordReads(root, cwd string, ev NormalizedEvent) error {
	if ev.SessionID == "" || ev.SessionID == "unknown" {
		return nil
	}
	requests, output := readRequests(cwd, ev)
	if len(requests) == 0 || output == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return nil
	}
	event := readEvent{At: time.Now().UTC(), Session: fmt.Sprintf("%x", sha256.Sum256([]byte(ev.Harness+"\x00"+ev.SessionID)))}
	if ev.ToolUseID != "" {
		event.Call = fmt.Sprintf("%x", sha256.Sum256([]byte(event.Session+"\x00"+ev.ToolUseID)))
	}
	// Keep one large command from monopolizing the hook.
	for _, req := range requests[:min(len(requests), 16)] {
		if output == "" {
			break
		}
		if r, n := matchRead(root, req, output); n > 0 {
			event.Reads = append(event.Reads, r)
			output = output[n:]
		}
	}
	if len(event.Reads) == 0 {
		return nil
	}
	return appendJSONLine(readLog(root), event)
}
