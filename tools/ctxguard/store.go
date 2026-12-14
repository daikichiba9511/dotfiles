package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

var safeIDRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func SanitizeID(raw string) string {
	cleaned := safeIDRe.ReplaceAllString(strings.TrimSpace(raw), "_")
	if len(cleaned) > 120 {
		cleaned = cleaned[:120]
	}
	if cleaned == "" {
		return "unknown"
	}
	return cleaned
}

func WorkspaceKey(repoRoot, branch string) string {
	sum := sha256.Sum256([]byte(repoRoot))
	digest := hex.EncodeToString(sum[:])[:12]
	if branch == "" {
		branch = "detached"
	}
	safeBranch := SanitizeID(branch)
	if len(safeBranch) > 40 {
		safeBranch = safeBranch[:40]
	}
	return fmt.Sprintf("%s--%s", digest, safeBranch)
}

func marshalJSONPretty(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func marshalJSONCompact(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func atomicWriteJSON(path string, data any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	payload, err := marshalJSONPretty(data)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, fmt.Sprintf(".%s.*.tmp", filepath.Base(path)))
	if err != nil {
		return err
	}
	tmpName := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := f.Write(payload); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func readJSONMap(path string) map[string]any {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func LockedJSON(path string, fn func(data map[string]any) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	lockPath := filepath.Join(dir, fmt.Sprintf(".%s.lock", filepath.Base(path)))
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer lockFile.Close()

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
	}()

	data := readJSONMap(path)
	if data == nil {
		data = map[string]any{}
	}
	if err := fn(data); err != nil {
		return err
	}
	return atomicWriteJSON(path, data)
}

func SessionPath(harness, sessionID string) string {
	return filepath.Join(GetStateDir(), "sessions", fmt.Sprintf("%s-%s.json", SanitizeID(harness), SanitizeID(sessionID)))
}

func StatuslineCachePath(harness, sessionID string) string {
	return filepath.Join(GetStateDir(), "statusline", fmt.Sprintf("%s-%s.json", SanitizeID(harness), SanitizeID(sessionID)))
}

func WorkspaceDir(repoRoot, branch string) string {
	return filepath.Join(GetStateDir(), "workspaces", WorkspaceKey(repoRoot, branch))
}

func LatestHandoffPath(repoRoot, branch string) string {
	return filepath.Join(WorkspaceDir(repoRoot, branch), "latest_handoff.json")
}

func SaveHandoff(repoRoot, branch string, handoff map[string]any) (string, error) {
	wsDir := WorkspaceDir(repoRoot, branch)
	hid := getString(handoff, "handoff_id")
	if hid == "" {
		hid = fmt.Sprintf("hf_%d", time.Now().Unix())
	}
	histPath := filepath.Join(wsDir, "history", SanitizeID(hid)+".json")
	if err := atomicWriteJSON(histPath, handoff); err != nil {
		return "", err
	}
	latest := filepath.Join(wsDir, "latest_handoff.json")
	if err := atomicWriteJSON(latest, handoff); err != nil {
		return "", err
	}
	return latest, nil
}

func LoadLatestHandoff(repoRoot, branch string) map[string]any {
	return readJSONMap(LatestHandoffPath(repoRoot, branch))
}

func AutoResumeStatePath(repoRoot, branch string) string {
	return filepath.Join(WorkspaceDir(repoRoot, branch), "auto_resume.json")
}

func MarkPendingAutoResume(repoRoot, branch, handoffID, handoffPath, sourceHarness, sourceSessionID, reason string) error {
	if repoRoot == "" || handoffID == "" {
		return nil
	}
	now := float64(time.Now().UnixNano()) / 1e9
	return LockedJSON(AutoResumeStatePath(repoRoot, branch), func(st map[string]any) error {
		st["handoff_id"] = handoffID
		st["handoff_path"] = handoffPath
		st["source_harness"] = sourceHarness
		st["source_session_id"] = sourceSessionID
		st["reason"] = reason
		st["created_at"] = now
		st["consumed"] = false
		st["consumed_by"] = ""
		delete(st, "consumed_at")
		return nil
	})
}

func ConsumePendingAutoResume(repoRoot, branch, targetHarness, targetSessionID string, ttlMinutes, now float64) (map[string]any, string, bool) {
	if repoRoot == "" {
		return nil, "", false
	}
	if ttlMinutes <= 0 {
		ttlMinutes = 30
	}
	var matchedID string
	var ok bool
	_ = LockedJSON(AutoResumeStatePath(repoRoot, branch), func(st map[string]any) error {
		if len(st) == 0 || getBool(st, "consumed") {
			return nil
		}
		hid := getString(st, "handoff_id")
		if hid == "" {
			return nil
		}
		srcSID := getString(st, "source_session_id")
		if srcSID != "" && targetSessionID != "" && srcSID == targetSessionID {
			return nil
		}
		createdAt := getFloat(st, "created_at")
		if createdAt <= 0 || (now-createdAt) > ttlMinutes*60.0 {
			return nil
		}
		st["consumed"] = true
		st["consumed_by"] = targetHarness + ":" + targetSessionID
		st["consumed_at"] = now
		matchedID = hid
		ok = true
		return nil
	})
	if !ok {
		return nil, "", false
	}
	hf := LoadLatestHandoff(repoRoot, branch)
	if hf == nil {
		return nil, "", false
	}
	return hf, matchedID, true
}

func SaveAuditVerdict(auditID string, verdict map[string]any) (string, error) {
	path := filepath.Join(GetStateDir(), "audits", SanitizeID(auditID), "verdict.json")
	if err := atomicWriteJSON(path, verdict); err != nil {
		return "", err
	}
	return path, nil
}

func LoadStatuslineCache(harness, sessionID string, maxAgeSeconds float64) map[string]any {
	data := readJSONMap(StatuslineCachePath(harness, sessionID))
	if data == nil {
		return nil
	}
	ts, ok := getFloatOK(data, "updated_at")
	if ok && (float64(time.Now().UnixNano())/1e9-ts) <= maxAgeSeconds {
		return data
	}
	return nil
}

func WriteStatuslineCache(harness, sessionID string, payload map[string]any) error {
	cp := make(map[string]any, len(payload)+1)
	for k, v := range payload {
		cp[k] = v
	}
	cp["updated_at"] = float64(time.Now().UnixNano()) / 1e9
	return atomicWriteJSON(StatuslineCachePath(harness, sessionID), cp)
}

func AppendMetric(record map[string]any) error {
	return appendJSONLine(filepath.Join(GetStateDir(), "metrics.jsonl"), record)
}

func appendJSONLine(path string, record any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	lockPath := filepath.Join(dir, "."+filepath.Base(path)+".lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer lockFile.Close()
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
	}()

	line, err := marshalJSONCompact(record)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func resolveRealPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	// Resolve deepest existing ancestor so non-existent leaf paths still normalize symlinks (e.g. /var -> /private/var on macOS).
	cur := abs
	var rest []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
		cur = parent
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{real}, rest...)
			return filepath.Join(parts...)
		}
	}
	return abs
}

func ListSessions(cwdFilter string) []map[string]any {
	sessionsDir := filepath.Join(GetStateDir(), "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return nil
	}
	type fileItem struct {
		path  string
		mtime time.Time
	}
	var files []fileItem
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileItem{
			path:  filepath.Join(sessionsDir, e.Name()),
			mtime: info.ModTime(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].mtime.After(files[j].mtime)
	})

	normFilter := ""
	if cwdFilter != "" {
		normFilter = resolveRealPath(cwdFilter)
	}
	var results []map[string]any
	for _, f := range files {
		data := readJSONMap(f.path)
		if data == nil {
			continue
		}
		if normFilter != "" {
			scwd := getString(data, "cwd")
			if scwd == "" {
				scwd = getString(data, "repo_root")
			}
			if scwd != "" && resolveRealPath(scwd) != normFilter {
				continue
			}
		}
		results = append(results, data)
	}
	return results
}

func LoadSession(harness, sessionID string) map[string]any {
	return readJSONMap(SessionPath(harness, sessionID))
}

// Type-safe JSON map helpers.

func getString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	default:
		return fmt.Sprintf("%v", s)
	}
}

func getBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

func getFloatOK(m map[string]any, key string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func getFloat(m map[string]any, key string) float64 {
	f, _ := getFloatOK(m, key)
	return f
}

func getInt(m map[string]any, key string) int {
	f, ok := getFloatOK(m, key)
	if !ok {
		return 0
	}
	return int(f)
}

func getMap(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	sub, _ := m[key].(map[string]any)
	return sub
}

func getSlice(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	s, _ := m[key].([]any)
	return s
}

func getMapSlice(m map[string]any, key string) []map[string]any {
	if m == nil {
		return nil
	}
	switch raw := m[key].(type) {
	case []map[string]any:
		return raw
	case []any:
		out := make([]map[string]any, 0, len(raw))
		for _, item := range raw {
			if sub, ok := item.(map[string]any); ok {
				out = append(out, sub)
			}
		}
		return out
	default:
		return nil
	}
}

func getStringSlice(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	switch raw := m[key].(type) {
	case []string:
		return raw
	case []any:
		out := make([]string, 0, len(raw))
		for _, item := range raw {
			if s, ok := item.(string); ok {
				out = append(out, s)
			} else if item != nil {
				out = append(out, fmt.Sprintf("%v", item))
			}
		}
		return out
	default:
		return nil
	}
}
