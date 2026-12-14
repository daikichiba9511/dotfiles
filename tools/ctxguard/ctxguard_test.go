package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initTempGitRepo(t *testing.T, base string) string {
	t.Helper()
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Tester")
	if err := os.WriteFile(filepath.Join(repo, "src", "auth.py"), []byte("def verify(x):\n    return x > 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "initial commit")
	return repo
}

func setupTestEnv(t *testing.T) (string, string) {
	t.Helper()
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "state")
	cfgPath := filepath.Join(tmp, "config.json")
	cfg := map[string]any{
		"thresholds": map[string]any{
			"enforcement":                 "lock",
			"warn_ctx_pct":                55,
			"lock_ctx_pct":             70,
			"hard_lock_ctx_pct":        85,
			"warn_ctx_tokens":          120000,
			"lock_ctx_tokens":          160000,
			"hard_lock_ctx_tokens":     200000,
			"warn_active_minutes":      50,
			"lock_active_minutes":      65,
			"warn_tool_calls":          120,
			"lock_tool_calls":          150,
			"drain_max_tool_calls":     30,
			"drain_max_active_minutes": 15,
			"active_gap_cap_seconds":   300,
			"extend_active_minutes":       15,
			"extend_tool_calls":           30,
			"lock_on_compaction":          true,
			"max_compactions":             0,
			"compaction_debounce_seconds": 120,
		},
	}
	b, _ := json.Marshal(cfg)
	if err := os.WriteFile(cfgPath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CTXGUARD_STATE_DIR", stateDir)
	t.Setenv("CTXGUARD_CONFIG", cfgPath)
	t.Setenv("CTXGUARD_PUEUE_BIN", "")
	t.Setenv("CTXGUARD_ROLE", "")
	t.Setenv("CTXGUARD_DEPTH", "")
	repo := initTempGitRepo(t, tmp)
	return tmp, repo
}

func TestAgyWarnOnceAnd1MAbsoluteTokenLock(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	tr := filepath.Join(tmp, "agy_transcript.jsonl")
	if err := os.WriteFile(tr, []byte(`{"created_at":"2026-12-10T01:00:00Z","input_tokens":125000}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// statusLine reports 12.5% (1M window) — absolute token cap MUST still trigger WARN!
	agyStatuslineTap(map[string]any{
		"conversationId": "conv-1",
		"context_window": map[string]any{"used_percentage": 12.5},
	})

	var out1 bytes.Buffer
	rc1 := runAgyHook("PreInvocation", map[string]any{
		"conversationId": "conv-1",
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Fix auth",
	}, &out1)
	if rc1 != 0 {
		t.Fatalf("rc1 = %d", rc1)
	}
	var res1 map[string]any
	if err := json.Unmarshal(out1.Bytes(), &res1); err != nil {
		t.Fatal(err)
	}
	steps := getMapSlice(res1, "injectSteps")
	if len(steps) == 0 || !strings.Contains(getString(getMap(steps[0], "systemMessage"), "systemMessage"), "WARN") {
		t.Fatalf("expected WARN injectSteps, got: %s", out1.String())
	}

	// Second invocation at same level must NOT inject again
	var out2 bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "conv-1",
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Fix auth",
	}, &out2)
	if strings.TrimSpace(out2.String()) != "{}" {
		t.Fatalf("expected empty {}, got: %s", out2.String())
	}

	// Cross 160k tokens -> LOCKED + terminate + mechanical handoff
	f, err := os.OpenFile(tr, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"created_at":"2026-12-10T01:05:00Z","input_tokens":165000}` + "\n")
	_ = f.Close()

	var out3 bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "conv-1",
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Continue",
	}, &out3)
	var res3 map[string]any
	_ = json.Unmarshal(out3.Bytes(), &res3)
	if getString(res3, "terminationBehavior") != "terminate" {
		t.Fatalf("expected terminate, got: %s", out3.String())
	}

	// Subsequent PreToolUse must be denied
	var out4 bytes.Buffer
	runAgyHook("PreToolUse", map[string]any{
		"conversationId": "conv-1",
		"cwd":            repo,
		"toolCall":       map[string]any{"name": "edit_file", "args": map[string]any{"Path": "src/auth.py"}},
	}, &out4)
	var res4 map[string]any
	_ = json.Unmarshal(out4.Bytes(), &res4)
	if getString(res4, "decision") != "deny" {
		t.Fatalf("expected deny, got: %s", out4.String())
	}

	// Mechanical handoff saved with raw user input and zero model prose
	realRepo := resolveRealPath(repo)
	hf := LoadLatestHandoff(realRepo, "master")
	if hf == nil {
		hf = LoadLatestHandoff(realRepo, "main")
	}
	if hf == nil {
		t.Fatal("expected handoff to be saved")
	}
	inputs := getMapSlice(hf, "user_inputs")
	if len(inputs) == 0 || getString(inputs[0], "raw_text") != "Fix auth" {
		t.Fatalf("unexpected user_inputs: %v", inputs)
	}
	if _, ok := hf["model_facts"]; ok {
		t.Fatal("handoff must not contain model_facts")
	}
	if _, ok := hf["next_steps"]; ok {
		t.Fatal("handoff must not contain next_steps")
	}
}

func TestClaudePreCompactLocksAndBlocks(t *testing.T) {
	_, repo := setupTestEnv(t)
	var out, errBuf bytes.Buffer
	rc := runClaudeHook("PreCompact", map[string]any{"session_id": "cl-1", "cwd": repo}, &out, &errBuf)
	if rc != 2 || !strings.Contains(errBuf.String(), "compaction_detected") {
		t.Fatalf("expected exit 2 with compaction_detected, got rc=%d err=%q", rc, errBuf.String())
	}

	var out2, errBuf2 bytes.Buffer
	rc2 := runClaudeHook("PreToolUse", map[string]any{
		"session_id": "cl-1",
		"cwd":        repo,
		"tool_name":  "Bash",
		"tool_input": map[string]any{"command": "ls"},
	}, &out2, &errBuf2)
	if rc2 != 2 {
		t.Fatalf("expected exit 2 on subsequent PreToolUse, got %d", rc2)
	}
}

func TestCodexTokenCountAndDenySchema(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	tr := filepath.Join(tmp, "rollout-codex-1.jsonl")
	// Soft limit exceeded mid-turn (182k >= 160k, < 200k hard limit) -> DRAINING, not hard-denied mid-turn
	line := `{"timestamp":"2026-12-10T01:00:00Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":182000,"cached_input_tokens":100000,"output_tokens":1200,"total_tokens":183200},"model_context_window":258400}}}` + "\n"
	if err := os.WriteFile(tr, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	var outPre, errBuf bytes.Buffer
	rc := runCodexHook("PreToolUse", map[string]any{
		"session_id":      "cdx-1",
		"cwd":             repo,
		"transcript_path": tr,
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": "pytest"},
	}, &outPre, &errBuf)
	if rc != 0 || strings.TrimSpace(outPre.String()) != "" {
		t.Fatalf("expected allow (DRAINING) on mid-turn soft limit, rc=%d out=%q", rc, outPre.String())
	}

	// PostToolUse injects DRAIN guidance once via hookSpecificOutput.additionalContext
	var outPost, errPost bytes.Buffer
	rcPost := runCodexHook("PostToolUse", map[string]any{
		"session_id":      "cdx-1",
		"cwd":             repo,
		"transcript_path": tr,
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": "pytest"},
		"tool_output":     map[string]any{"exit_code": 0},
	}, &outPost, &errPost)
	if rcPost != 0 {
		t.Fatalf("rcPost=%d", rcPost)
	}
	var resPost map[string]any
	if err := json.Unmarshal(outPost.Bytes(), &resPost); err != nil {
		t.Fatalf("invalid PostToolUse json: %s", outPost.String())
	}
	hsoPost := getMap(resPost, "hookSpecificOutput")
	if getString(hsoPost, "hookEventName") != "PostToolUse" || !strings.Contains(getString(hsoPost, "additionalContext"), "DRAIN") {
		t.Fatalf("expected PostToolUse DRAIN additionalContext, got: %s", outPost.String())
	}

	// Second PostToolUse must not duplicate DRAIN notice
	var outPost2, errPost2 bytes.Buffer
	runCodexHook("PostToolUse", map[string]any{
		"session_id":      "cdx-1",
		"cwd":             repo,
		"transcript_path": tr,
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": "pytest"},
		"tool_output":     map[string]any{"exit_code": 0},
	}, &outPost2, &errPost2)
	if strings.TrimSpace(outPost2.String()) != "" {
		t.Fatalf("expected no duplicate PostToolUse notice, got: %s", outPost2.String())
	}

	// Stop locks the draining session; subsequent PreToolUse returns deny schema
	var outStop, errStop bytes.Buffer
	runCodexHook("Stop", map[string]any{"session_id": "cdx-1", "cwd": repo, "transcript_path": tr}, &outStop, &errStop)
	if sess := LoadSession("codex", "cdx-1"); getString(sess, "state") != "LOCKED" {
		t.Fatalf("expected LOCKED after Stop, got %+v", sess)
	}

	var outDeny, errDeny bytes.Buffer
	rcDeny := runCodexHook("PreToolUse", map[string]any{
		"session_id":      "cdx-1",
		"cwd":             repo,
		"transcript_path": tr,
		"tool_name":       "Bash",
		"tool_input":      map[string]any{"command": "pytest"},
	}, &outDeny, &errDeny)
	if rcDeny != 0 {
		t.Fatalf("rcDeny=%d", rcDeny)
	}
	var res map[string]any
	if err := json.Unmarshal(outDeny.Bytes(), &res); err != nil {
		t.Fatalf("invalid json: %s", outDeny.String())
	}
	if getString(getMap(res, "hookSpecificOutput"), "permissionDecision") != "deny" {
		t.Fatalf("expected deny, got: %s", outDeny.String())
	}
}

func TestOvernightIdleCappedAndExtendOnlyAddsTime(t *testing.T) {
	_, repo := setupTestEnv(t)
	HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "session_start", SessionID: "idle-1", Cwd: repo})

	_ = LockedJSON(SessionPath("claude", "idle-1"), func(sess map[string]any) error {
		sess["last_event_at"] = float64(time.Now().Unix()) - 12*3600
		return nil
	})
	dec := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "user_prompt", SessionID: "idle-1", Cwd: repo, PromptText: "Good morning"})
	if dec.Action != "allow" {
		t.Fatalf("expected allow after overnight idle, got %+v", dec)
	}
	sess := LoadSession("claude", "idle-1")
	if getFloat(sess, "active_seconds") > 301.0 {
		t.Fatalf("expected active_seconds <= 301, got %f", getFloat(sess, "active_seconds"))
	}

	_ = LockedJSON(SessionPath("claude", "idle-1"), func(s map[string]any) error {
		s["active_seconds"] = 55.0 * 60.0
		return nil
	})
	decWarn := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "user_prompt", SessionID: "idle-1", Cwd: repo, PromptText: "Almost done"})
	if decWarn.Action != "warn_once" {
		t.Fatalf("expected warn_once, got %+v", decWarn)
	}

	var out, errBuf bytes.Buffer
	rc := runCLI([]string{"extend", "--session", "claude:idle-1"}, strings.NewReader(""), &out, &errBuf)
	if rc != 0 {
		t.Fatalf("extend failed rc=%d err=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "+15m") || !strings.Contains(out.String(), "Remaining until lock:") || !strings.Contains(out.String(), "active=25.0m left (55.0/80m)") {
		t.Fatalf("unexpected extend output: %s", out.String())
	}

	_ = LockedJSON(SessionPath("claude", "idle-1"), func(s map[string]any) error {
		s["active_seconds"] = 70.0 * 60.0
		return nil
	})
	decOK := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "pre_tool", SessionID: "idle-1", Cwd: repo, ToolName: "Read", ToolInput: map[string]any{"file_path": "src/auth.py"}})
	if decOK.Action != "allow" {
		t.Fatalf("expected allow at 70m extended, got %+v", decOK)
	}

	_ = LockedJSON(SessionPath("claude", "idle-1"), func(s map[string]any) error {
		s["ctx_tokens"] = 161000
		return nil
	})
	// Soft token cap mid-turn enters DRAINING (even when extended); next user turn locks immediately
	decDrain := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "pre_tool", SessionID: "idle-1", Cwd: repo, ToolName: "Read", ToolInput: map[string]any{"file_path": "src/auth.py"}})
	if decDrain.Action != "allow" || decDrain.State != "DRAINING" {
		t.Fatalf("expected allow/DRAINING at 161k tokens mid-turn, got %+v", decDrain)
	}
	decLock := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "user_prompt", SessionID: "idle-1", Cwd: repo, PromptText: "Next turn"})
	if decLock.Action != "deny" || decLock.State != "LOCKED" {
		t.Fatalf("expected deny/LOCKED at turn boundary at 161k tokens even when extended, got %+v", decLock)
	}
}

func TestHistoryBlockReflectExemptionAndAgyCurrentArtifacts(t *testing.T) {
	_, repo := setupTestEnv(t)
	home, _ := os.UserHomeDir()

	d1 := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "pre_tool", SessionID: "hist-1", Cwd: repo,
		ToolName: "Read", ToolInput: map[string]any{"file_path": filepath.Join(home, ".claude", "projects", "foo", "old.jsonl")},
	})
	if d1.Action != "deny" {
		t.Fatalf("expected deny on old transcript, got %+v", d1)
	}

	dExt := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "pre_tool", SessionID: "hist-1", Cwd: repo,
		ToolName: "Bash", ToolInput: map[string]any{"command": "ctxguard extend"},
	})
	if dExt.Action != "deny" {
		t.Fatalf("expected deny on self-extend, got %+v", dExt)
	}

	HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "user_prompt", SessionID: "hist-1", Cwd: repo,
		PromptText: "/reflect このセッションを振り返って",
	})
	d2 := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "pre_tool", SessionID: "hist-1", Cwd: repo,
		ToolName: "Read", ToolInput: map[string]any{"file_path": filepath.Join(home, ".claude", "projects", "foo", "old.jsonl")},
	})
	if d2.Action != "allow" {
		t.Fatalf("expected allow after /reflect, got %+v", d2)
	}

	dArt := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_tool", SessionID: "agy-cur", Cwd: repo,
		ToolName: "read_file", ToolInput: map[string]any{"Path": filepath.Join(home, ".gemini", "antigravity-cli", "brain", "agy-cur", "spec.md")},
	})
	if dArt.Action != "allow" {
		t.Fatalf("expected allow on current agy artifact, got %+v", dArt)
	}
	dOwnTr := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_tool", SessionID: "agy-cur", Cwd: repo,
		ToolName: "read_file", ToolInput: map[string]any{"Path": filepath.Join(home, ".gemini", "antigravity-cli", "brain", "agy-cur", ".system_generated", "logs", "transcript.jsonl")},
	})
	if dOwnTr.Action != "deny" {
		t.Fatalf("expected deny on own agy transcript, got %+v", dOwnTr)
	}
	dOther := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_tool", SessionID: "agy-cur", Cwd: repo,
		ToolName: "read_file", ToolInput: map[string]any{"Path": filepath.Join(home, ".gemini", "antigravity-cli", "brain", "other-conv", "spec.md")},
	})
	if dOther.Action != "deny" {
		t.Fatalf("expected deny on other agy conv, got %+v", dOther)
	}
}

func TestStaleCheckReceiptAndCommandSanitization(t *testing.T) {
	_, repo := setupTestEnv(t)
	if got := SanitizeCommand("pytest -q # model smuggled note: next try B"); got != "pytest -q" {
		t.Fatalf("unexpected sanitized command: %q", got)
	}
	if got := SanitizeCommand("echo 'next step: refactor auth'"); got != "" {
		t.Fatalf("expected trivial print to be rejected, got: %q", got)
	}

	HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "post_tool", SessionID: "st-1", Cwd: repo,
		ToolName:   "Bash",
		ToolInput:  map[string]any{"command": "pytest -q # secret comment"},
		ToolOutput: map[string]any{"exit_code": 0, "stderr": ""},
	})
	if err := os.WriteFile(filepath.Join(repo, "src", "auth.py"), []byte("def verify(x):\n    return False  # broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sess := LoadSession("claude", "st-1")
	hf, _, err := GenerateHandoff(sess, "test")
	if err != nil {
		t.Fatal(err)
	}
	checks := getMapSlice(getMap(hf, "command_ledger"), "check_receipts")
	if len(checks) == 0 || getString(checks[0], "cmd") != "pytest -q" || !getBool(checks[0], "stale") {
		t.Fatalf("unexpected check_receipts: %+v", checks)
	}
	foundStale := false
	for _, oi := range getMapSlice(hf, "open_items") {
		if getString(oi, "kind") == "STALE_CHECKS" {
			foundStale = true
		}
	}
	if !foundStale {
		t.Fatalf("expected STALE_CHECKS in open_items: %+v", hf["open_items"])
	}
	if md := RenderResumeMarkdown(hf); !strings.Contains(md, "STALE") {
		t.Fatalf("expected STALE in resume markdown: %s", md)
	}
}

func TestCleanroomAuditPacketExcludesMemosGitAndCanary(t *testing.T) {
	_, repo := setupTestEnv(t)
	canary := "SECRET_OLD_AGENT_RATIONALE_999"
	_ = os.WriteFile(filepath.Join(repo, "src", "auth.py"), []byte("def verify(x):\n    return x >= 0  # type: ignore\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "PLAN.md"), []byte("# Plan\n"+canary+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "NOTES.md"), []byte(canary+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "RELEASE_PLAN.md"), []byte("Explicitly requested release plan\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(repo, ".claude"), 0o755)
	_ = os.WriteFile(filepath.Join(repo, ".claude", "scratch.md"), []byte(canary+"\n"), 0o644)

	baseSHA, _ := runGit(repo, []string{"rev-parse", "HEAD"}, 5*time.Second)
	_, packet, auditRoot, err := BuildCleanroomPacket(
		repo,
		baseSHA,
		[]map[string]any{{"raw_text": "verify(0) を True にし、RELEASE_PLAN.md を作成して"}},
		nil,
		`python3 -c 'import sys; sys.path.insert(0, "src"); import auth; assert auth.verify(0)'`,
		30,
		120000,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(auditRoot)

	if strings.Contains(getString(packet, "deliverable_diff"), canary) {
		t.Fatal("canary leaked into deliverable_diff")
	}
	for _, excluded := range []string{".git", "PLAN.md", "NOTES.md", ".claude"} {
		if _, err := os.Stat(filepath.Join(auditRoot, "workspace", excluded)); err == nil {
			t.Fatalf("%s should have been excluded from cleanroom workspace", excluded)
		}
	}
	if _, err := os.Stat(filepath.Join(auditRoot, "workspace", "RELEASE_PLAN.md")); err != nil {
		t.Fatal("explicitly requested RELEASE_PLAN.md must be kept")
	}
	if getInt(getMap(packet, "independent_test_receipt"), "exit_code") != 0 {
		t.Fatalf("expected test_receipt exit_code 0, got %+v", packet["independent_test_receipt"])
	}
	flagged := getStringSlice(packet, "flagged_added_comments_or_suppressions")
	hasTypeIgnore := false
	for _, c := range flagged {
		if strings.Contains(c, "type: ignore") {
			hasTypeIgnore = true
		}
	}
	if !hasTypeIgnore {
		t.Fatalf("expected type: ignore in flagged comments, got %+v", flagged)
	}
}

func TestAuditorRecursionGuard(t *testing.T) {
	_, repo := setupTestEnv(t)
	t.Setenv("CTXGUARD_ROLE", "auditor")
	dec := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "pre_tool", SessionID: "aud-1", Cwd: repo,
		ToolName: "Bash", ToolInput: map[string]any{"command": "rm -rf /"},
	})
	if dec.Action != "deny" || dec.State != "AUDITOR" {
		t.Fatalf("expected deny/AUDITOR, got %+v", dec)
	}
}

func TestPueueAutoDiscoveryFilteringMergeAndFailOpen(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	otherRepo := filepath.Join(tmp, "other_repo")
	_ = os.MkdirAll(otherRepo, 0o755)
	xdgData := filepath.Join(tmp, "xdg_data")
	logDir := filepath.Join(xdgData, "pueue", "task_logs")
	_ = os.MkdirAll(logDir, 0o755)
	_ = os.WriteFile(filepath.Join(logDir, "102.log"), []byte("epoch 1 loss 0.5\n"), 0o644)
	t.Setenv("XDG_DATA_HOME", xdgData)

	payload := map[string]any{
		"groups": map[string]any{
			"gpu":      map[string]any{"status": "Running", "parallel_tasks": 1},
			"analysis": map[string]any{"status": "Paused", "parallel_tasks": 1},
		},
		"tasks": map[string]any{
			"101": map[string]any{
				"id": 101, "command": "uv run python train.py --fold 0 # smuggled next step: try lr=1e-4",
				"path": repo, "group": "gpu", "dependencies": []int{}, "label": "exp010:fold0",
				"status": "Running", "start": "2026-12-10T10:00:00+09:00",
			},
			"102": map[string]any{
				"id": 102, "command": "uv run python eval.py --fold 0",
				"path": filepath.Join(repo, "src"), "group": "analysis", "dependencies": []int{101},
				"label": "exp010:eval", "status": "Queued",
			},
			"103": map[string]any{
				"id": 103, "command": "uv run python train.py --fold 1",
				"path": repo, "group": "gpu", "dependencies": []int{}, "label": "exp010:fold1-paused",
				"status": map[string]any{"Paused": map[string]any{"start": "2026-12-10T09:00:00+09:00"}},
			},
			"104": map[string]any{
				"id": 104, "command": "uv run python submit.py",
				"path": repo, "group": "gpu", "dependencies": []int{102}, "label": "exp010:scheduled",
				"status": map[string]any{"Stashed": map[string]any{"enqueue_at": "2026-12-10T18:00:00+09:00"}},
			},
			"105": map[string]any{
				"id": 105, "command": "uv run python old_stash.py",
				"path": repo, "group": "gpu", "dependencies": []int{}, "label": "old:unscheduled",
				"status": map[string]any{"Stashed": map[string]any{"enqueue_at": nil}},
			},
			"106": map[string]any{
				"id": 106, "command": "uv run python other_project.py",
				"path": otherRepo, "group": "gpu", "dependencies": []int{}, "label": "other:job",
				"status": "Running",
			},
			"107": map[string]any{
				"id": 107, "command": "uv run python done_job.py",
				"path": repo, "group": "gpu", "dependencies": []int{}, "label": "done:job",
				"status": map[string]any{"Done": "Success"},
			},
		},
	}
	payloadFile := filepath.Join(tmp, "pueue_status.json")
	pb, _ := json.Marshal(payload)
	_ = os.WriteFile(payloadFile, pb, 0o644)

	fakePueue := filepath.Join(tmp, "fake_pueue")
	_ = os.WriteFile(fakePueue, []byte("#!/bin/sh\ncat '"+payloadFile+"'\n"), 0o755)
	t.Setenv("CTXGUARD_PUEUE_BIN", fakePueue)

	HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "user_prompt", SessionID: "pueue-1", Cwd: repo, PromptText: "exp010 を実行して"})

	var out, errBuf bytes.Buffer
	runCLI([]string{"job", "pueue:101", "outputs/exp010/metrics.json", "--status", "queued", "--session", "claude:pueue-1"}, strings.NewReader(""), &out, &errBuf)
	runCLI([]string{"job", "wandb:run-1", "outputs/exp010/wandb.log", "--status", "running", "--session", "claude:pueue-1"}, strings.NewReader(""), &out, &errBuf)
	runCLI([]string{"job", "wandb:run-1", "outputs/exp010/wandb.log", "--status", "done", "--session", "claude:pueue-1"}, strings.NewReader(""), &out, &errBuf)

	sess := LoadSession("claude", "pueue-1")
	hf, _, err := GenerateHandoff(sess, "test_pueue")
	if err != nil {
		t.Fatal(err)
	}
	jobs := getMapSlice(getMap(hf, "command_ledger"), "running_external_jobs")
	byID := map[string]map[string]any{}
	for _, j := range jobs {
		byID[getString(j, "job_id")] = j
	}
	wantIDs := []string{"wandb:run-1", "pueue:101", "pueue:103", "pueue:102", "pueue:104"}
	if len(byID) != len(wantIDs) {
		t.Fatalf("unexpected job set: %+v", byID)
	}
	for _, id := range wantIDs {
		if _, ok := byID[id]; !ok {
			t.Fatalf("missing job %s", id)
		}
	}
	if getString(byID["wandb:run-1"], "status") != "done" {
		t.Fatalf("expected wandb:run-1 done, got %+v", byID["wandb:run-1"])
	}
	if getString(byID["pueue:101"], "status") != "running" ||
		getString(byID["pueue:101"], "artifact_path") != "outputs/exp010/metrics.json" ||
		getString(byID["pueue:101"], "command") != "uv run python train.py --fold 0" {
		t.Fatalf("unexpected pueue:101: %+v", byID["pueue:101"])
	}
	if getString(byID["pueue:102"], "group_status") != "Paused" ||
		getString(byID["pueue:102"], "artifact_path") != filepath.Join(logDir, "102.log") {
		t.Fatalf("unexpected pueue:102: %+v", byID["pueue:102"])
	}
	if getString(byID["pueue:103"], "artifact_path") != "pueue log 103" {
		t.Fatalf("unexpected pueue:103: %+v", byID["pueue:103"])
	}
	if getString(byID["pueue:104"], "enqueue_at") != "2026-12-10T18:00:00+09:00" {
		t.Fatalf("unexpected pueue:104: %+v", byID["pueue:104"])
	}

	md := RenderResumeMarkdown(hf)
	for _, sub := range []string{
		"`pueue:101` status=`running` group=`gpu` label=`exp010:fold0`",
		"group=`analysis (Paused)`",
		"deps=`[101]`",
		"cmd: `uv run python train.py --fold 0`",
	} {
		if !strings.Contains(md, sub) {
			t.Fatalf("expected %q in markdown:\n%s", sub, md)
		}
	}
	if strings.Contains(md, "smuggled") {
		t.Fatalf("smuggled comment leaked into markdown:\n%s", md)
	}

	// Fail-open when pueue exits non-zero
	brokenPueue := filepath.Join(tmp, "broken_pueue")
	_ = os.WriteFile(brokenPueue, []byte("#!/bin/sh\necho 'daemon not running' >&2\nexit 1\n"), 0o755)
	t.Setenv("CTXGUARD_PUEUE_BIN", brokenPueue)
	hfFail, _, err := GenerateHandoff(sess, "test_pueue_fail_open")
	if err != nil {
		t.Fatal(err)
	}
	failJobs := getMapSlice(getMap(hfFail, "command_ledger"), "running_external_jobs")
	if len(failJobs) != 2 {
		t.Fatalf("expected only 2 manual jobs on fail-open, got %+v", failJobs)
	}
}

func TestAgyMidTurnDrainingAndStopLock(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	tr := filepath.Join(tmp, "agy_drain.jsonl")
	_ = os.WriteFile(tr, []byte(`{"created_at":"2026-12-10T01:00:00Z","input_tokens":50000}`+"\n"), 0o644)

	// Start turn (invocationNum=0) under threshold
	var out0 bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "agy-drain-1",
		"invocationNum":  0,
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Implement feature X end-to-end",
	}, &out0)
	if strings.TrimSpace(out0.String()) != "{}" {
		t.Fatalf("expected empty {} at turn start, got: %s", out0.String())
	}

	// Cross soft token limit (165k >= 160k, < 200k hard limit) mid-turn
	f, err := os.OpenFile(tr, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"created_at":"2026-12-10T01:05:00Z","input_tokens":165000}` + "\n")
	_ = f.Close()

	// PreToolUse mid-turn must NOT hard-cut; enters DRAINING
	var outTool bytes.Buffer
	runAgyHook("PreToolUse", map[string]any{
		"conversationId": "agy-drain-1",
		"cwd":            repo,
		"transcriptPath": tr,
		"toolCall":       map[string]any{"name": "edit_file", "args": map[string]any{"Path": "src/auth.py"}},
	}, &outTool)
	var resTool map[string]any
	_ = json.Unmarshal(outTool.Bytes(), &resTool)
	if getString(resTool, "decision") != "allow" {
		t.Fatalf("expected allow during DRAINING, got: %s", outTool.String())
	}
	if badge := agyStatuslineTap(map[string]any{"conversationId": "agy-drain-1"}); !strings.HasPrefix(badge, "DRAIN(") {
		t.Fatalf("expected DRAIN(...) badge, got: %q", badge)
	}

	// Mid-turn follow-up PreInvocation (invocationNum=1) injects DRAIN notice once without terminating
	var outInv1 bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "agy-drain-1",
		"invocationNum":  1,
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Implement feature X end-to-end",
	}, &outInv1)
	var resInv1 map[string]any
	_ = json.Unmarshal(outInv1.Bytes(), &resInv1)
	if getString(resInv1, "terminationBehavior") != "" {
		t.Fatalf("expected no terminate during mid-turn DRAINING, got: %s", outInv1.String())
	}
	steps1 := getMapSlice(resInv1, "injectSteps")
	if len(steps1) == 0 || !strings.Contains(getString(getMap(steps1[0], "systemMessage"), "systemMessage"), "[ctxguard DRAIN]") {
		t.Fatalf("expected [ctxguard DRAIN] injectSteps, got: %s", outInv1.String())
	}

	// Next mid-turn follow-up PreInvocation (invocationNum=2) must NOT re-inject
	var outInv2 bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "agy-drain-1",
		"invocationNum":  2,
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Implement feature X end-to-end",
	}, &outInv2)
	if strings.TrimSpace(outInv2.String()) != "{}" {
		t.Fatalf("expected empty {} on second mid-turn invocation, got: %s", outInv2.String())
	}

	// Stop hook transitions DRAINING -> LOCKED and saves mechanical handoff
	var outStop bytes.Buffer
	runAgyHook("Stop", map[string]any{
		"conversationId": "agy-drain-1",
		"cwd":            repo,
		"transcriptPath": tr,
	}, &outStop)
	sess := LoadSession("agy", "agy-drain-1")
	if getString(sess, "state") != "LOCKED" || getString(sess, "handoff_path") == "" {
		t.Fatalf("expected LOCKED with handoff after Stop, got: %+v", sess)
	}

	// Next user turn (invocationNum=0) must terminate
	var outNext bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "agy-drain-1",
		"invocationNum":  0,
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Another task",
	}, &outNext)
	var resNext map[string]any
	_ = json.Unmarshal(outNext.Bytes(), &resNext)
	if getString(resNext, "terminationBehavior") != "terminate" {
		t.Fatalf("expected terminate on next turn after Stop lock, got: %s", outNext.String())
	}
}

func TestDrainSafetyValvesAndHardLock(t *testing.T) {
	_, repo := setupTestEnv(t)

	// 1) Drain tool call safety valve (+30 tools) triggers hard lock mid-turn
	HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "session_start", SessionID: "sv-tools", Cwd: repo})
	_ = LockedJSON(SessionPath("agy", "sv-tools"), func(s map[string]any) error {
		s["tool_calls"] = 150
		return nil
	})
	d1 := HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "pre_tool", SessionID: "sv-tools", Cwd: repo, ToolName: "read_file"})
	if d1.Action != "allow" || d1.State != "DRAINING" {
		t.Fatalf("expected allow/DRAINING at 150 tools, got %+v", d1)
	}
	_ = LockedJSON(SessionPath("agy", "sv-tools"), func(s map[string]any) error {
		s["tool_calls"] = 180 // +30 tools since drain started at 150
		return nil
	})
	d2 := HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "pre_tool", SessionID: "sv-tools", Cwd: repo, ToolName: "read_file"})
	if d2.Action != "deny" || d2.State != "LOCKED" || !strings.Contains(d2.Reason, "drain_tool_calls") {
		t.Fatalf("expected hard deny on drain tool safety valve, got %+v", d2)
	}

	// 2) Drain active minutes safety valve (+15m) triggers hard lock mid-turn
	HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "session_start", SessionID: "sv-time", Cwd: repo})
	_ = LockedJSON(SessionPath("claude", "sv-time"), func(s map[string]any) error {
		s["active_seconds"] = 66.0 * 60.0
		return nil
	})
	dt1 := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "pre_tool", SessionID: "sv-time", Cwd: repo, ToolName: "Read"})
	if dt1.Action != "allow" || dt1.State != "DRAINING" {
		t.Fatalf("expected allow/DRAINING at 66m, got %+v", dt1)
	}
	_ = LockedJSON(SessionPath("claude", "sv-time"), func(s map[string]any) error {
		s["active_seconds"] = 82.0 * 60.0 // +16m since drain started
		return nil
	})
	dt2 := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "pre_tool", SessionID: "sv-time", Cwd: repo, ToolName: "Read"})
	if dt2.Action != "deny" || dt2.State != "LOCKED" || !strings.Contains(dt2.Reason, "drain_active_min") {
		t.Fatalf("expected hard deny on drain active_min safety valve, got %+v", dt2)
	}

	// 3) Hard token ceiling (200k) triggers immediate hard lock mid-turn without DRAINING
	HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "session_start", SessionID: "sv-hard", Cwd: repo})
	_ = LockedJSON(SessionPath("agy", "sv-hard"), func(s map[string]any) error {
		s["ctx_tokens"] = 205000
		return nil
	})
	dh := HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "pre_invocation", InvocationNum: 3, SessionID: "sv-hard", Cwd: repo})
	if dh.Action != "deny" || dh.State != "LOCKED" || !strings.Contains(dh.Reason, "hard_ctx_tokens") {
		t.Fatalf("expected immediate hard deny at 205k tokens, got %+v", dh)
	}
}

func TestClaudePostToolDrainNoticeAndExtendClearsTimeDrain(t *testing.T) {
	_, repo := setupTestEnv(t)
	HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "session_start", SessionID: "cl-drain", Cwd: repo})
	_ = LockedJSON(SessionPath("claude", "cl-drain"), func(s map[string]any) error {
		s["active_seconds"] = 66.0 * 60.0 // > 65m soft lock
		return nil
	})

	// Mid-turn PostToolUse delivers DRAIN notice via hookSpecificOutput.additionalContext
	var outPost, errPost bytes.Buffer
	rc := runClaudeHook("PostToolUse", map[string]any{
		"session_id": "cl-drain",
		"cwd":        repo,
		"tool_name":  "Read",
		"tool_input": map[string]any{"file_path": "src/auth.py"},
	}, &outPost, &errPost)
	if rc != 0 {
		t.Fatalf("rc=%d err=%s", rc, errPost.String())
	}
	var resPost map[string]any
	if err := json.Unmarshal(outPost.Bytes(), &resPost); err != nil {
		t.Fatalf("invalid json: %s", outPost.String())
	}
	hso := getMap(resPost, "hookSpecificOutput")
	if getString(hso, "hookEventName") != "PostToolUse" || !strings.Contains(getString(hso, "additionalContext"), "[ctxguard DRAIN]") {
		t.Fatalf("expected Claude PostToolUse DRAIN notice, got: %s", outPost.String())
	}

	// Human runs `ctxguard extend` (+15m -> 80m) while DRAINING on time -> clears DRAINING back to WARNED
	var outExt, errExt bytes.Buffer
	rcExt := runCLI([]string{"extend", "--session", "claude:cl-drain"}, strings.NewReader(""), &outExt, &errExt)
	if rcExt != 0 {
		t.Fatalf("extend failed: rc=%d err=%s", rcExt, errExt.String())
	}
	if sess := LoadSession("claude", "cl-drain"); getString(sess, "state") != "WARNED" {
		t.Fatalf("expected WARNED after extend clears time drain, got %+v", sess)
	}

	// Stop should NOT lock now because extend cleared the soft limit
	var outStop, errStop bytes.Buffer
	runClaudeHook("Stop", map[string]any{"session_id": "cl-drain", "cwd": repo}, &outStop, &errStop)
	if sess := LoadSession("claude", "cl-drain"); getString(sess, "state") == "LOCKED" {
		t.Fatalf("expected session to remain unlocked after extend, got %+v", sess)
	}
}

func TestMaxCompactionsMultiLapFinalLapPctGatingAndDebounce(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	// Override config with max_compactions=2
	cfgPath := filepath.Join(tmp, "config.json")
	cfg := map[string]any{
		"thresholds": map[string]any{
			"enforcement":                 "lock",
			"warn_ctx_pct":                60,
			"lock_ctx_pct":                75,
			"hard_lock_ctx_pct":           85,
			"warn_ctx_tokens":             240000,
			"lock_ctx_tokens":             320000,
			"hard_lock_ctx_tokens":        380000,
			"warn_active_minutes":         150,
			"lock_active_minutes":         210,
			"warn_tool_calls":             300,
			"lock_tool_calls":             400,
			"drain_max_tool_calls":        30,
			"drain_max_active_minutes":    15,
			"active_gap_cap_seconds":      300,
			"extend_active_minutes":       30,
			"extend_tool_calls":           60,
			"lock_on_compaction":          true,
			"max_compactions":             2,
			"compaction_debounce_seconds": 120,
		},
	}
	b, _ := json.Marshal(cfg)
	if err := os.WriteFile(cfgPath, b, 0o644); err != nil {
		t.Fatal(err)
	}

	tr := filepath.Join(tmp, "claude_cmp.jsonl")
	_ = os.WriteFile(tr, []byte(`{"timestamp":"2026-12-10T01:00:00Z","message":{"usage":{"input_tokens":180000}}}`+"\n"), 0o644)

	// Lap 1 (compactions=0 < 2): 90% ctx_pct MUST NOT trigger lock/drain so harness auto-compaction can run
	claudeStatuslineTap(map[string]any{
		"session_id":     "cmp-1",
		"context_window": map[string]any{"used_percentage": 90.0},
	})
	dLap1 := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "pre_tool", SessionID: "cmp-1", Cwd: repo, TranscriptPath: tr, ToolName: "Read",
	})
	if dLap1.Action != "allow" || dLap1.State == "DRAINING" || dLap1.State == "LOCKED" {
		t.Fatalf("expected allow (not draining/locked) on lap 1 at 90%%, got %+v", dLap1)
	}

	// 1st PreCompact -> allowed (count=1 <= 2), stale 90% statusline cache ignored
	var out1, err1 bytes.Buffer
	rc1 := runClaudeHook("PreCompact", map[string]any{"session_id": "cmp-1", "cwd": repo, "transcript_path": tr}, &out1, &err1)
	if rc1 != 0 {
		t.Fatalf("expected 1st PreCompact allowed, got rc=%d err=%s", rc1, err1.String())
	}

	// Immediately append compact_boundary + sharp token drop -> MUST be debounced (no double-count!)
	f, _ := os.OpenFile(tr, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(`{"timestamp":"2026-12-10T01:01:00Z","type":"system","subtype":"compact_boundary"}` + "\n")
	_, _ = f.WriteString(`{"timestamp":"2026-12-10T01:01:02Z","message":{"usage":{"input_tokens":28000}}}` + "\n")
	_ = f.Close()

	var outPost1, errPost1 bytes.Buffer
	runClaudeHook("PostToolUse", map[string]any{
		"session_id": "cmp-1", "cwd": repo, "transcript_path": tr, "tool_name": "Read",
	}, &outPost1, &errPost1)
	sess1 := LoadSession("claude", "cmp-1")
	if sessionCompactionCount(sess1) != 1 {
		t.Fatalf("expected compaction_count=1 after debounced boundary+drop, got %d", sessionCompactionCount(sess1))
	}
	if !strings.Contains(outPost1.String(), "Compaction 1/2") {
		t.Fatalf("expected Compaction 1/2 INFO notice, got: %s", outPost1.String())
	}
	if _, hasPct := getFloatOK(sess1, "ctx_pct"); hasPct {
		t.Fatalf("expected stale pre-compaction ctx_pct to stay ignored, got %v", sess1["ctx_pct"])
	}

	// Simulate time passing past debounce window, then 2nd PreCompact -> allowed (final lap, count=2)
	_ = LockedJSON(SessionPath("claude", "cmp-1"), func(s map[string]any) error {
		s["last_compaction_at"] = float64(time.Now().Unix()) - 300
		return nil
	})
	var out2, err2 bytes.Buffer
	rc2 := runClaudeHook("PreCompact", map[string]any{"session_id": "cmp-1", "cwd": repo, "transcript_path": tr}, &out2, &err2)
	if rc2 != 0 {
		t.Fatalf("expected 2nd PreCompact allowed (final lap), got rc=%d err=%s", rc2, err2.String())
	}
	var outPost2, errPost2 bytes.Buffer
	runClaudeHook("PostToolUse", map[string]any{
		"session_id": "cmp-1", "cwd": repo, "transcript_path": tr, "tool_name": "Read",
	}, &outPost2, &errPost2)
	if !strings.Contains(outPost2.String(), "Compaction 2/2") {
		t.Fatalf("expected Compaction 2/2 final-lap WARN notice, got: %s", outPost2.String())
	}

	// Fresh statusline update on final lap at 78% -> NOW ctx_pct gating activates and enters DRAINING
	time.Sleep(10 * time.Millisecond)
	badge := claudeStatuslineTap(map[string]any{
		"session_id":     "cmp-1",
		"context_window": map[string]any{"used_percentage": 78.0},
	})
	if !strings.Contains(badge, "c2") {
		t.Fatalf("expected badge to include c2, got %q", badge)
	}
	dFinal := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "pre_tool", SessionID: "cmp-1", Cwd: repo, TranscriptPath: tr, ToolName: "Read",
	})
	if dFinal.Action != "allow" || dFinal.State != "DRAINING" {
		t.Fatalf("expected DRAINING at 78%% on final lap, got %+v", dFinal)
	}

	// 3rd PreCompact (count=3 > 2) -> immediate hard lock (exit 2) + metric records compaction_count
	_ = LockedJSON(SessionPath("claude", "cmp-1"), func(s map[string]any) error {
		s["last_compaction_at"] = float64(time.Now().Unix()) - 300
		return nil
	})
	var out3, err3 bytes.Buffer
	rc3 := runClaudeHook("PreCompact", map[string]any{"session_id": "cmp-1", "cwd": repo, "transcript_path": tr}, &out3, &err3)
	if rc3 != 2 || !strings.Contains(err3.String(), "compaction_detected (3>2)") {
		t.Fatalf("expected exit 2 on 3rd PreCompact, got rc=%d err=%q", rc3, err3.String())
	}
	metricsRaw, err := os.ReadFile(filepath.Join(tmp, "state", "metrics.jsonl"))
	if err != nil || !strings.Contains(string(metricsRaw), `"compaction_count":3`) {
		t.Fatalf("expected compaction_count:3 in metrics.jsonl, err=%v content=%s", err, string(metricsRaw))
	}
}

func TestAgyTokenDropCompactionMultiLapAndFinalLapTokenCap(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	cfgPath := filepath.Join(tmp, "config.json")
	cfg := map[string]any{
		"thresholds": map[string]any{
			"enforcement":                 "lock",
			"warn_ctx_pct":                60,
			"lock_ctx_pct":                75,
			"hard_lock_ctx_pct":           85,
			"warn_ctx_tokens":             120000,
			"lock_ctx_tokens":             160000,
			"hard_lock_ctx_tokens":        200000,
			"warn_active_minutes":         150,
			"lock_active_minutes":         210,
			"warn_tool_calls":             300,
			"lock_tool_calls":             400,
			"drain_max_tool_calls":        30,
			"drain_max_active_minutes":    15,
			"active_gap_cap_seconds":      300,
			"extend_active_minutes":       30,
			"extend_tool_calls":           60,
			"lock_on_compaction":          true,
			"max_compactions":             2,
			"compaction_debounce_seconds": 120,
		},
	}
	b, _ := json.Marshal(cfg)
	_ = os.WriteFile(cfgPath, b, 0o644)

	// 1) 1M window model: before the final lap (compactions=0 < 2), the ctx_tokens cap does not apply,
	// so the harness can reach its own auto-compaction. On the final lap the same tokens trigger DRAINING.
	tr1m := filepath.Join(tmp, "agy_1m.jsonl")
	_ = os.WriteFile(tr1m, []byte(`{"created_at":"2026-12-10T01:00:00Z","input_tokens":165000}`+"\n"), 0o644)
	agyStatuslineTap(map[string]any{"conversationId": "agy-1m", "context_window": map[string]any{"used_percentage": 16.5}})
	d1m := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_tool", SessionID: "agy-1m", Cwd: repo, TranscriptPath: tr1m, ToolName: "read_file",
	})
	if d1m.Action != "allow" || d1m.State != "ACTIVE" {
		t.Fatalf("expected no ctx_tokens cap on lap 1, got %+v", d1m)
	}
	_ = LockedJSON(SessionPath("agy", "agy-1m"), func(s map[string]any) error {
		s["compaction_count"] = 2
		return nil
	})
	dFinal := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_tool", SessionID: "agy-1m", Cwd: repo, TranscriptPath: tr1m, ToolName: "read_file",
	})
	if dFinal.Action != "allow" || dFinal.State != "DRAINING" {
		t.Fatalf("expected ctx_tokens cap to trigger DRAINING on the final lap, got %+v", dFinal)
	}

	// 2) Token-drop heuristic increments compaction_count once and resets lap_max_ctx_tokens (no repeat false trigger)
	trDrop := filepath.Join(tmp, "agy_drop.jsonl")
	_ = os.WriteFile(trDrop, []byte(`{"created_at":"2026-12-10T01:00:00Z","input_tokens":140000}`+"\n"), 0o644)
	HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "pre_invocation", InvocationNum: 0, SessionID: "agy-drop", Cwd: repo, TranscriptPath: trDrop, PromptText: "Investigate"})

	f, _ := os.OpenFile(trDrop, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(`{"created_at":"2026-12-10T01:05:00Z","input_tokens":30000}` + "\n")
	_ = f.Close()
	dDrop := HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "pre_invocation", InvocationNum: 1, SessionID: "agy-drop", Cwd: repo, TranscriptPath: trDrop})
	if dDrop.Action != "warn_once" || !strings.Contains(dDrop.SystemNotice, "Compaction 1/2") {
		t.Fatalf("expected Compaction 1/2 notice after token drop, got %+v", dDrop)
	}

	// Advance past debounce; subsequent low token reading (35k) must NOT re-trigger compaction
	_ = LockedJSON(SessionPath("agy", "agy-drop"), func(s map[string]any) error {
		s["last_compaction_at"] = float64(time.Now().Unix()) - 300
		return nil
	})
	f2, _ := os.OpenFile(trDrop, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f2.WriteString(`{"created_at":"2026-12-10T01:10:00Z","input_tokens":35000}` + "\n")
	_ = f2.Close()
	HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "pre_invocation", InvocationNum: 2, SessionID: "agy-drop", Cwd: repo, TranscriptPath: trDrop})
	if sess := LoadSession("agy", "agy-drop"); sessionCompactionCount(sess) != 1 {
		t.Fatalf("expected compaction_count to stay 1 after lap_max reset, got %d", sessionCompactionCount(sess))
	}
}

func TestWarnEnforcementModeAutoHandoffNoBlockAndLegacyLockRescue(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	cfgPath := filepath.Join(tmp, "config.json")
	cfg := map[string]any{
		"thresholds": map[string]any{
			"enforcement":                 "warn",
			"warn_ctx_pct":                60,
			"lock_ctx_pct":                75,
			"hard_lock_ctx_pct":           85,
			"warn_ctx_tokens":             120000,
			"lock_ctx_tokens":             160000,
			"hard_lock_ctx_tokens":        200000,
			"warn_active_minutes":         150,
			"lock_active_minutes":         210,
			"warn_tool_calls":             300,
			"lock_tool_calls":             400,
			"drain_max_tool_calls":        30,
			"drain_max_active_minutes":    15,
			"active_gap_cap_seconds":      300,
			"extend_active_minutes":       30,
			"extend_tool_calls":           60,
			"lock_on_compaction":          false, // 圧縮を周として数えず、トークン数の上限を初めから効かせる
			"max_compactions":             2,
			"compaction_debounce_seconds": 120,
		},
	}
	b, _ := json.Marshal(cfg)
	_ = os.WriteFile(cfgPath, b, 0o644)

	tr := filepath.Join(tmp, "agy_warn_mode.jsonl")
	_ = os.WriteFile(tr, []byte(`{"created_at":"2026-12-10T01:00:00Z","input_tokens":250000}`+"\n"), 0o644)

	// Exceeding hard token limit in warn mode MUST NOT terminate; auto-saves handoff and notifies once
	var out1 bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "warn-1",
		"invocationNum":  0,
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Keep working on kaggle experiment",
	}, &out1)
	var res1 map[string]any
	_ = json.Unmarshal(out1.Bytes(), &res1)
	if getString(res1, "terminationBehavior") != "" {
		t.Fatalf("expected no terminate in warn mode, got: %s", out1.String())
	}
	steps := getMapSlice(res1, "injectSteps")
	if len(steps) == 0 || !strings.Contains(getString(getMap(steps[0], "systemMessage"), "systemMessage"), "[ctxguard HANDOFF]") {
		t.Fatalf("expected [ctxguard HANDOFF] notice, got: %s", out1.String())
	}
	sess := LoadSession("agy", "warn-1")
	if getString(sess, "state") != "HANDOFF_READY" || getString(sess, "handoff_path") == "" {
		t.Fatalf("expected HANDOFF_READY with saved handoff, got: %+v", sess)
	}
	if badge := agyStatuslineTap(map[string]any{"conversationId": "warn-1"}); !strings.HasPrefix(badge, "HANDOFF(") {
		t.Fatalf("expected HANDOFF(...) badge, got %q", badge)
	}

	// Second invocation does not re-inject and allows PreToolUse
	var out2 bytes.Buffer
	runAgyHook("PreInvocation", map[string]any{
		"conversationId": "warn-1",
		"invocationNum":  0,
		"cwd":            repo,
		"transcriptPath": tr,
		"lastUserInput":  "Continue",
	}, &out2)
	if strings.TrimSpace(out2.String()) != "{}" {
		t.Fatalf("expected empty {} on subsequent invocation, got: %s", out2.String())
	}
	var outTool bytes.Buffer
	runAgyHook("PreToolUse", map[string]any{
		"conversationId": "warn-1",
		"cwd":            repo,
		"toolCall":       map[string]any{"name": "read_file", "args": map[string]any{"Path": "src/auth.py"}},
	}, &outTool)
	var resTool map[string]any
	_ = json.Unmarshal(outTool.Bytes(), &resTool)
	if getString(resTool, "decision") != "allow" {
		t.Fatalf("expected PreToolUse allow in warn mode, got: %s", outTool.String())
	}

	// History block & self-unlock prevention MUST still be enforced in warn mode
	dSelfUnlock := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_tool", SessionID: "warn-1", Cwd: repo,
		ToolName: "run_command", ToolInput: map[string]any{"CommandLine": "ctxguard unlock"},
	})
	if dSelfUnlock.Action != "deny" {
		t.Fatalf("expected self-unlock to be denied even in warn mode, got %+v", dSelfUnlock)
	}

	// Pre-existing LOCKED session (from prior lock mode) is automatically rescued in warn mode
	HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "session_start", SessionID: "legacy-locked", Cwd: repo})
	_ = LockedJSON(SessionPath("agy", "legacy-locked"), func(s map[string]any) error {
		s["state"] = "LOCKED"
		s["lock_reason"] = "ctx_tokens=372855>=320000"
		s["ctx_tokens"] = 372855
		return nil
	})
	dRescue := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_invocation", InvocationNum: 0, SessionID: "legacy-locked", Cwd: repo, PromptText: "Resume work",
	})
	if dRescue.Action == "deny" || dRescue.State != "HANDOFF_READY" {
		t.Fatalf("expected legacy LOCKED session to be rescued into HANDOFF_READY, got %+v", dRescue)
	}
}

func TestCompactAutoRecoveryAndHumanUnlockInLockMode(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	cfgPath := filepath.Join(tmp, "config.json")
	cfg := map[string]any{
		"thresholds": map[string]any{
			"enforcement":                 "lock",
			"warn_ctx_pct":                60,
			"lock_ctx_pct":                75,
			"hard_lock_ctx_pct":           85,
			"warn_ctx_tokens":             120000,
			"lock_ctx_tokens":             160000,
			"hard_lock_ctx_tokens":        200000,
			"warn_active_minutes":         150,
			"lock_active_minutes":         210,
			"warn_tool_calls":             300,
			"lock_tool_calls":             400,
			"drain_max_tool_calls":        30,
			"drain_max_active_minutes":    15,
			"active_gap_cap_seconds":      300,
			"extend_active_minutes":       30,
			"extend_tool_calls":           60,
			"lock_on_compaction":          false, // 圧縮を周として数えず、トークン数の上限を初めから効かせる
			"max_compactions":             2,
			"compaction_debounce_seconds": 120,
		},
	}
	b, _ := json.Marshal(cfg)
	_ = os.WriteFile(cfgPath, b, 0o644)

	// 1) Agy: locked by hard_ctx_tokens -> /compact drops tokens -> auto-recovers!
	trAgy := filepath.Join(tmp, "agy_recover.jsonl")
	_ = os.WriteFile(trAgy, []byte(`{"created_at":"2026-12-10T01:00:00Z","input_tokens":210000}`+"\n"), 0o644)
	dLocked := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_invocation", InvocationNum: 0, SessionID: "rec-agy", Cwd: repo, TranscriptPath: trAgy, PromptText: "Start",
	})
	if dLocked.Action != "deny" || dLocked.State != "LOCKED" {
		t.Fatalf("expected LOCKED at 210k tokens, got %+v", dLocked)
	}
	// Simulate /compact reducing transcript tokens to 30k
	f, _ := os.OpenFile(trAgy, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(`{"created_at":"2026-12-10T01:05:00Z","input_tokens":30000}` + "\n")
	_ = f.Close()
	dRec := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_invocation", InvocationNum: 0, SessionID: "rec-agy", Cwd: repo, TranscriptPath: trAgy, PromptText: "After compact",
	})
	if dRec.Action == "deny" || dRec.State == "LOCKED" {
		t.Fatalf("expected auto-recovery after /compact drop, got %+v", dRec)
	}

	// 2) Claude: locked by ctx_tokens -> PreCompact allowed -> token drop auto-recovers!
	trCl := filepath.Join(tmp, "cl_recover.jsonl")
	_ = os.WriteFile(trCl, []byte(`{"timestamp":"2026-12-10T01:00:00Z","message":{"usage":{"input_tokens":210000}}}`+"\n"), 0o644)
	dClLock := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "user_prompt", SessionID: "rec-cl", Cwd: repo, TranscriptPath: trCl, PromptText: "Work",
	})
	if dClLock.Action != "deny" || dClLock.State != "LOCKED" {
		t.Fatalf("expected Claude LOCKED at 210k, got %+v", dClLock)
	}
	var outPC, errPC bytes.Buffer
	rcPC := runClaudeHook("PreCompact", map[string]any{"session_id": "rec-cl", "cwd": repo, "transcript_path": trCl}, &outPC, &errPC)
	if rcPC != 0 {
		t.Fatalf("expected PreCompact allowed for context-locked session with budget, rc=%d err=%s", rcPC, errPC.String())
	}
	fCl, _ := os.OpenFile(trCl, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = fCl.WriteString(`{"timestamp":"2026-12-10T01:02:00Z","message":{"usage":{"input_tokens":25000}}}` + "\n")
	_ = fCl.Close()
	dClRec := HandleNormalizedEvent(NormalizedEvent{
		Harness: "claude", Event: "user_prompt", SessionID: "rec-cl", Cwd: repo, TranscriptPath: trCl, PromptText: "Continue after compact",
	})
	if dClRec.Action == "deny" || dClRec.State == "LOCKED" {
		t.Fatalf("expected Claude auto-recovery after PreCompact + drop, got %+v", dClRec)
	}

	// 3) Human `ctxguard unlock` rescues any LOCKED session even while tokens remain over threshold
	HandleNormalizedEvent(NormalizedEvent{Harness: "agy", Event: "session_start", SessionID: "man-unlock", Cwd: repo})
	_ = LockedJSON(SessionPath("agy", "man-unlock"), func(s map[string]any) error {
		s["state"] = "LOCKED"
		s["lock_reason"] = "hard_ctx_tokens=250000>=200000"
		s["ctx_tokens"] = 250000
		return nil
	})
	var outUnl, errUnl bytes.Buffer
	rcUnl := runCLI([]string{"unlock", "--session", "agy:man-unlock"}, strings.NewReader(""), &outUnl, &errUnl)
	if rcUnl != 0 || !strings.Contains(outUnl.String(), "Unlocked agy:man-unlock") {
		t.Fatalf("unlock failed rc=%d out=%q err=%q", rcUnl, outUnl.String(), errUnl.String())
	}
	dAfterUnl := HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_invocation", InvocationNum: 0, SessionID: "man-unlock", Cwd: repo, PromptText: "Keep going",
	})
	if dAfterUnl.Action == "deny" || dAfterUnl.State == "LOCKED" {
		t.Fatalf("expected unlocked session to continue without re-locking, got %+v", dAfterUnl)
	}
}

func TestAutoResumeOnSessionStartAcrossHarnessesAndGuards(t *testing.T) {
	tmp, repo := setupTestEnv(t)
	cfgPath := filepath.Join(tmp, "config.json")
	cfg := map[string]any{
		"thresholds": map[string]any{
			"enforcement":                 "warn",
			"warn_ctx_pct":                60,
			"lock_ctx_pct":                75,
			"hard_lock_ctx_pct":           85,
			"warn_ctx_tokens":             120000,
			"lock_ctx_tokens":             160000,
			"hard_lock_ctx_tokens":        200000,
			"warn_active_minutes":         150,
			"lock_active_minutes":         210,
			"warn_tool_calls":             300,
			"lock_tool_calls":             400,
			"drain_max_tool_calls":        30,
			"drain_max_active_minutes":    15,
			"active_gap_cap_seconds":      300,
			"extend_active_minutes":       30,
			"extend_tool_calls":           60,
			"lock_on_compaction":          false, // 圧縮を周として数えず、トークン数の上限を初めから効かせる
			"max_compactions":             2,
			"compaction_debounce_seconds": 120,
		},
		"handoff": map[string]any{
			"auto_resume_on_session_start": true,
			"auto_resume_ttl_minutes":      30,
			"auto_resume_max_chars":        8000,
		},
	}
	b, _ := json.Marshal(cfg)
	_ = os.WriteFile(cfgPath, b, 0o644)

	// 1) Agy: Stop saves handoff -> new conversation SessionStart auto-injects once (with user_markdown)
	tr := filepath.Join(tmp, "agy_ar.jsonl")
	_ = os.WriteFile(tr, []byte(`{"created_at":"2026-12-10T01:00:00Z","input_tokens":180000}`+"\n"), 0o644)
	HandleNormalizedEvent(NormalizedEvent{
		Harness: "agy", Event: "pre_invocation", InvocationNum: 0, SessionID: "old-agy", Cwd: repo, TranscriptPath: tr, PromptText: "Train Fold 3 model",
	})
	var outStop bytes.Buffer
	runAgyHook("Stop", map[string]any{"conversationId": "old-agy", "cwd": repo, "transcriptPath": tr}, &outStop)

	var outStartAgy bytes.Buffer
	runAgyHook("SessionStart", map[string]any{"conversationId": "new-agy", "cwd": repo}, &outStartAgy)
	var resAgy map[string]any
	if err := json.Unmarshal(outStartAgy.Bytes(), &resAgy); err != nil {
		t.Fatalf("invalid agy SessionStart json: %s", outStartAgy.String())
	}
	steps := getMapSlice(resAgy, "injectSteps")
	if len(steps) == 0 {
		t.Fatalf("expected injectSteps on new agy SessionStart, got: %s", outStartAgy.String())
	}
	sm := getMap(steps[0], "systemMessage")
	if !strings.Contains(getString(sm, "systemMessage"), "AUTO-RESUME") || !strings.Contains(getString(sm, "systemMessage"), "Train Fold 3 model") {
		t.Fatalf("expected AUTO-RESUME with raw requirement, got: %+v", sm)
	}
	if !strings.Contains(getString(getMap(sm, "metadata"), "user_markdown"), "ctxguard auto-resume") {
		t.Fatalf("expected user_markdown notice, got: %+v", sm)
	}

	// Consumed: a second new session must NOT inject the same handoff again
	var outStartAgy2 bytes.Buffer
	runAgyHook("SessionStart", map[string]any{"conversationId": "new-agy-2", "cwd": repo}, &outStartAgy2)
	if strings.TrimSpace(outStartAgy2.String()) != "{}" {
		t.Fatalf("expected empty {} after handoff already consumed, got: %s", outStartAgy2.String())
	}

	// 2) Claude: manual `ctxguard handoff` -> compact SessionStart skips -> clear SessionStart injects!
	var outHf, errHf bytes.Buffer
	if rc := runCLI([]string{"handoff", "--session", "agy:old-agy"}, strings.NewReader(""), &outHf, &errHf); rc != 0 {
		t.Fatalf("manual handoff failed: rc=%d err=%s", rc, errHf.String())
	}
	var outClCompact, errClCompact bytes.Buffer
	runClaudeHook("SessionStart", map[string]any{"session_id": "cl-compact", "cwd": repo, "source": "compact"}, &outClCompact, &errClCompact)
	if strings.TrimSpace(outClCompact.String()) != "" {
		t.Fatalf("expected compact SessionStart to skip auto-resume, got: %s", outClCompact.String())
	}
	var outClClear, errClClear bytes.Buffer
	runClaudeHook("SessionStart", map[string]any{"session_id": "cl-clear", "cwd": repo, "source": "clear"}, &outClClear, &errClClear)
	var resCl map[string]any
	if err := json.Unmarshal(outClClear.Bytes(), &resCl); err != nil {
		t.Fatalf("invalid claude SessionStart json: %s", outClClear.String())
	}
	hsoCl := getMap(resCl, "hookSpecificOutput")
	if getString(hsoCl, "hookEventName") != "SessionStart" || !strings.Contains(getString(hsoCl, "additionalContext"), "Train Fold 3 model") {
		t.Fatalf("expected Claude SessionStart auto-resume, got: %s", outClClear.String())
	}

	// 3) Codex: SessionStart (source=clear) injects additionalContext; expired TTL is ignored
	runCLI([]string{"handoff", "--session", "agy:old-agy"}, strings.NewReader(""), &outHf, &errHf)
	var outCdx, errCdx bytes.Buffer
	runCodexHook("SessionStart", map[string]any{"session_id": "cdx-clear", "cwd": repo, "source": "clear"}, &outCdx, &errCdx)
	var resCdx map[string]any
	if err := json.Unmarshal(outCdx.Bytes(), &resCdx); err != nil {
		t.Fatalf("invalid codex SessionStart json: %s", outCdx.String())
	}
	if !strings.Contains(getString(getMap(resCdx, "hookSpecificOutput"), "additionalContext"), "AUTO-RESUME") {
		t.Fatalf("expected Codex SessionStart auto-resume, got: %s", outCdx.String())
	}

	// Expired TTL (> 30m) must NOT auto-resume
	runCLI([]string{"handoff", "--session", "agy:old-agy"}, strings.NewReader(""), &outHf, &errHf)
	repoRoot, branch := ResolveRepoInfo(repo)
	_ = LockedJSON(AutoResumeStatePath(repoRoot, branch), func(st map[string]any) error {
		st["created_at"] = float64(time.Now().Unix()) - 3600
		return nil
	})
	var outExpired bytes.Buffer
	runAgyHook("SessionStart", map[string]any{"conversationId": "expired-agy", "cwd": repo}, &outExpired)
	if strings.TrimSpace(outExpired.String()) != "{}" {
		t.Fatalf("expected empty {} for expired auto-resume TTL, got: %s", outExpired.String())
	}
}

func TestTokenWarnStatesRemainingUntilLockAndCompactions(t *testing.T) {
	_, repo := setupTestEnv(t)
	HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "session_start", SessionID: "warn-tok", Cwd: repo})
	_ = LockedJSON(SessionPath("claude", "warn-tok"), func(s map[string]any) error {
		s["ctx_tokens"] = 130000
		return nil
	})

	dec := HandleNormalizedEvent(NormalizedEvent{Harness: "claude", Event: "user_prompt", SessionID: "warn-tok", Cwd: repo, PromptText: "next"})

	if dec.Action != "warn_once" {
		t.Fatalf("expected warn_once, got %+v", dec)
	}
	for _, want := range []string{
		"警告の段階です (ctx_tokens=130000>=120000)",
		"作業は続けられます",
		"ctx_tokens が 160000 でロック (残り 30000。最後の周なので、次の圧縮はできない)",
		"圧縮は 0/0 回",
	} {
		if !strings.Contains(dec.SystemNotice, want) {
			t.Fatalf("notice lacks %q: %s", want, dec.SystemNotice)
		}
	}
}

func TestTokenThresholdsApplyOnlyOnTheFinalLap(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Thresholds.LockOnCompaction = true
	cfg.Thresholds.MaxCompactions = 2
	cfg.Thresholds.WarnCtxTokens = 240000
	cfg.Thresholds.LockCtxTokens = 320000
	cfg.Thresholds.HardLockCtxTokens = 380000

	// 圧縮が残っている周では、強制ロックの閾値を超えても止めない (ハーネスの自動の圧縮に任せる)
	early := checkThresholds(map[string]any{"ctx_tokens": 400000, "compaction_count": 1}, cfg)
	if early.WarnReason != "" || early.SoftLockReason != "" || early.HardLockReason != "" {
		t.Fatalf("expected no token threshold before the final lap, got %+v", early)
	}

	warned := checkThresholds(map[string]any{"ctx_tokens": 250000, "compaction_count": 2}, cfg)
	if warned.WarnReason != "ctx_tokens=250000>=240000" || warned.SoftLockReason != "" || warned.HardLockReason != "" {
		t.Fatalf("expected a token warning on the final lap, got %+v", warned)
	}

	locked := checkThresholds(map[string]any{"ctx_tokens": 330000, "compaction_count": 2}, cfg)
	if locked.SoftLockReason != "ctx_tokens=330000>=320000" {
		t.Fatalf("expected a token lock on the final lap, got %+v", locked)
	}

	stopped := checkThresholds(map[string]any{"ctx_tokens": 390000, "compaction_count": 2}, cfg)
	if stopped.HardLockReason != "hard_ctx_tokens=390000>=380000" {
		t.Fatalf("expected a hard token lock on the final lap, got %+v", stopped)
	}
}
