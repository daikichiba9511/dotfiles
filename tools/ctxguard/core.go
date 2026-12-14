package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	extendBypassRe = regexp.MustCompile(`\bctxguard\s+(?:extend|allow-history|unlock)\b`)
	shellWriteRe   = regexp.MustCompile(`(?:>>?|\b(?:rm|mv|cp|tee|sed\s+-i|perl\s+-i|chmod|chown|git\s+(?:commit|push|reset|checkout|apply))\b)`)
)

type HookDecision struct {
	Action       string // "allow" | "warn_once" | "deny"
	Reason       string
	SystemNotice string
	UserMarkdown string
	State        string
}

type NormalizedEvent struct {
	Harness        string
	Event          string
	SessionID      string
	Cwd            string
	TranscriptPath string
	PromptText     string
	ToolName       string
	ToolInput      map[string]any
	ToolOutput     map[string]any
	ToolResponse   any
	ToolUseID      string
	InvocationNum  int
	SessionSource  string // SessionStart source: "startup" | "clear" | "resume" | "compact"
}

func parseISOTS(raw string) (float64, bool) {
	if raw == "" {
		return 0, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return float64(t.UnixNano()) / 1e9, true
		}
	}
	return 0, false
}

func isAuditorProcess() bool {
	if os.Getenv("CTXGUARD_ROLE") == "auditor" {
		return true
	}
	if d, err := strconv.Atoi(strings.TrimSpace(os.Getenv("CTXGUARD_DEPTH"))); err == nil && d > 0 {
		return true
	}
	return false
}

func findCodexTranscript(sessionID string) string {
	if sessionID == "" || sessionID == "unknown" {
		return ""
	}
	home, _ := os.UserHomeDir()
	pattern := filepath.Join(home, ".codex", "sessions", "*", "*", "*", fmt.Sprintf("*%s*.jsonl", sessionID))
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		return ""
	}
	sort.Strings(matches)
	return matches[len(matches)-1]
}

func sessionCompactionCount(session map[string]any) int {
	c := getInt(session, "compaction_count")
	if c == 0 && getBool(session, "compaction_detected") {
		return 1
	}
	return c
}

func recordCompactionEvent(session map[string]any, now, debounceSec float64, currCtx int) bool {
	if debounceSec < 0 {
		debounceSec = 0
	}
	lastAt := getFloat(session, "last_compaction_at")
	if lastAt > 0 && debounceSec > 0 && (now-lastAt) < debounceSec {
		if currCtx > 0 {
			session["lap_max_ctx_tokens"] = currCtx
		}
		return false
	}
	count := sessionCompactionCount(session) + 1
	session["compaction_count"] = count
	session["compaction_detected"] = true
	session["last_compaction_at"] = now
	if currCtx > 0 {
		session["lap_max_ctx_tokens"] = currCtx
	} else {
		session["lap_max_ctx_tokens"] = 0
	}
	// Clear pre-compaction ctx_pct so stale statusline cache does not trigger false lock
	session["ctx_pct"] = nil
	return true
}

func updateTranscriptUsage(harness string, session map[string]any, transcriptPath string, now, debounceSec float64) bool {
	if transcriptPath == "" && harness == "codex" {
		transcriptPath = getString(session, "transcript_path")
		if transcriptPath == "" {
			transcriptPath = findCodexTranscript(getString(session, "session_id"))
		}
	}
	if transcriptPath == "" {
		return false
	}
	fi, err := os.Stat(transcriptPath)
	if err != nil || fi.IsDir() {
		return false
	}

	session["transcript_path"] = transcriptPath
	offset := int64(getInt(session, "transcript_offset"))
	size := fi.Size()
	if size < offset {
		offset = 0
	}
	if size == offset {
		return false
	}

	f, err := os.Open(transcriptPath)
	if err != nil {
		return false
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return false
	}
	chunk, err := io.ReadAll(f)
	if err != nil {
		return false
	}
	newOffset := offset + int64(len(chunk))
	session["transcript_offset"] = newOffset
	prevCtx := getInt(session, "ctx_tokens")
	compactionRecorded := false

	recordTokens := func(curr int) {
		if curr <= 0 {
			return
		}
		session["ctx_tokens"] = curr
		if curr > getInt(session, "max_seen_ctx_tokens") {
			session["max_seen_ctx_tokens"] = curr
		}
		if curr > getInt(session, "lap_max_ctx_tokens") {
			session["lap_max_ctx_tokens"] = curr
		}
	}

	for _, line := range strings.Split(string(chunk), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil || obj == nil {
			continue
		}

		if getFloat(session, "started_at") == 0 {
			tsRaw := getString(obj, "timestamp")
			if tsRaw == "" {
				tsRaw = getString(obj, "created_at")
			}
			if ts, ok := parseISOTS(tsRaw); ok {
				session["started_at"] = ts
			}
		}

		switch harness {
		case "codex":
			payload := getMap(obj, "payload")
			if getString(obj, "type") == "event_msg" && payload != nil {
				ptype := getString(payload, "type")
				if ptype == "context_compacted" || ptype == "compacted" {
					if recordCompactionEvent(session, now, debounceSec, 0) {
						compactionRecorded = true
					}
				} else if ptype == "token_count" {
					if info := getMap(payload, "info"); info != nil {
						if lastU := getMap(info, "last_token_usage"); lastU != nil {
							inp := getInt(lastU, "input_tokens")
							out := getInt(lastU, "output_tokens")
							tot := getInt(lastU, "total_tokens")
							if tot == 0 {
								tot = inp + out
							}
							curr := inp
							if curr <= 0 {
								curr = tot
							}
							recordTokens(curr)
						}
						if ctxWin, ok := getFloatOK(info, "model_context_window"); ok && ctxWin > 0 {
							session["model_context_window"] = int(ctxWin)
							if ct := getInt(session, "ctx_tokens"); ct > 0 {
								session["ctx_pct"] = math.Round((float64(ct)/ctxWin)*1000.0) / 10.0
							}
						}
					}
				}
			}

		case "claude":
			if getBool(obj, "isSidechain") {
				session["is_subagent"] = true
			}
			if getString(obj, "type") == "system" && getString(obj, "subtype") == "compact_boundary" {
				if recordCompactionEvent(session, now, debounceSec, 0) {
					compactionRecorded = true
				}
			}
			if msg := getMap(obj, "message"); msg != nil {
				if u := getMap(msg, "usage"); u != nil {
					curr := getInt(u, "input_tokens") + getInt(u, "cache_creation_input_tokens") + getInt(u, "cache_read_input_tokens")
					recordTokens(curr)
				}
			}

		case "agy":
			inp := getInt(obj, "input_tokens")
			cacheR := getInt(obj, "cache_read_tokens")
			var curr int
			if cacheR > 0 && inp < cacheR {
				curr = inp + cacheR
				if inp > curr {
					curr = inp
				}
			} else if inp > 0 {
				curr = inp
			} else {
				curr = cacheR
			}
			recordTokens(curr)
		}
	}

	currCtx := getInt(session, "ctx_tokens")
	lapMax := getInt(session, "lap_max_ctx_tokens")
	if lapMax == 0 {
		lapMax = getInt(session, "max_seen_ctx_tokens")
	}
	if lapMax >= 80000 && prevCtx >= 80000 && currCtx > 0 && currCtx < int(float64(lapMax)*0.60) {
		if recordCompactionEvent(session, now, debounceSec, currCtx) {
			compactionRecorded = true
		}
	}
	return compactionRecorded
}

func refreshStatuslineUsage(harness, sessionID string, session map[string]any) {
	cached := LoadStatuslineCache(harness, sessionID, 90.0)
	if cached == nil {
		return
	}
	if lastCmp := getFloat(session, "last_compaction_at"); lastCmp > 0 {
		if updatedAt, ok := getFloatOK(cached, "updated_at"); ok && updatedAt < lastCmp {
			return
		}
	}
	if pct, ok := getFloatOK(cached, "used_percentage"); ok && pct >= 0 {
		session["ctx_pct"] = math.Round(pct*10.0) / 10.0
	}
}

func checkHistoryBlock(sessionID string, session map[string]any, toolInput map[string]any, cfg Config, now float64) string {
	if !cfg.HistoryBlock.Enabled {
		return ""
	}
	cmdStr := getString(toolInput, "command")
	if cmdStr == "" {
		cmdStr = getString(toolInput, "CommandLine")
	}
	if cmdStr != "" && extendBypassRe.MatchString(cmdStr) {
		return "ctxguard: `ctxguard extend` / `allow-history` / `unlock` は人間が別ターミナルから直接実行してください。"
	}

	var targets []string
	for _, key := range []string{"file_path", "path", "Path", "TargetFile", "SearchPath", "DirectoryPath", "command", "CommandLine"} {
		if val, ok := toolInput[key].(string); ok && val != "" {
			targets = append(targets, val)
		}
	}
	if len(targets) == 0 {
		return ""
	}

	home, _ := os.UserHomeDir()
	stateDir := GetStateDir()
	blockedPrefixes := []string{
		filepath.Join(home, ".codex", "sessions"),
		filepath.Join(home, ".codex", "history.jsonl"),
		filepath.Join(home, ".codex", "memories"),
		filepath.Join(home, ".claude", "projects"),
		filepath.Join(home, ".claude", "history.jsonl"),
	}
	agyBrain := filepath.Join(home, ".gemini", "antigravity-cli", "brain")
	agyAppBrain := filepath.Join(home, ".gemini", "antigravity", "brain")

	allowUntil := getFloat(session, "allow_history_read_until")
	historyAllowed := now < allowUntil

	for _, raw := range targets {
		expanded := strings.ReplaceAll(strings.ReplaceAll(raw, "~", home), "$HOME", home)
		if strings.Contains(expanded, stateDir) {
			return "ctxguard: 状態ディレクトリへの直接アクセスは禁止されています。"
		}

		for _, pref := range blockedPrefixes {
			if strings.Contains(expanded, pref) {
				if historyAllowed && !shellWriteRe.MatchString(cmdStr) {
					return ""
				}
				return fmt.Sprintf("ctxguard: 過去セッション履歴 (%s) の検索・読取はノイズ混入防止のため遮断されています。 /reflect または /automate-me を人間が明示起動した場合のみ許可されます。", pref)
			}
		}

		for _, brainRoot := range []string{agyBrain, agyAppBrain} {
			if strings.Contains(expanded, brainRoot) {
				isTranscript := strings.Contains(expanded, "transcript") && strings.Contains(expanded, ".system_generated/logs")
				isCurrent := sessionID != "" && sessionID != "unknown" && strings.Contains(expanded, brainRoot+"/"+sessionID)
				if isCurrent && !isTranscript {
					continue
				}
				if historyAllowed && !shellWriteRe.MatchString(cmdStr) {
					return ""
				}
				return "ctxguard: 過去の Antigravity トランスクリプト・他セッション領域へのアクセスは遮断されています。 /reflect または /automate-me を人間が明示起動した場合のみ許可されます。"
			}
		}
	}
	return ""
}

func recordPostToolTelemetry(session map[string]any, ev NormalizedEvent) {
	toolName, toolInput, toolOutput := ev.ToolName, ev.ToolInput, ev.ToolOutput
	cwd := getString(session, "cwd")
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	repoRoot, _ := ResolveRepoInfo(cwd)
	if err := recordReads(repoRoot, cwd, ev); err != nil {
		fmt.Fprintln(os.Stderr, "ctxguard: read metrics:", err)
	}

	tLower := strings.ToLower(toolName)
	filePath := getString(toolInput, "file_path")
	if filePath == "" {
		filePath = getString(toolInput, "path")
	}
	if filePath == "" {
		filePath = getString(toolInput, "Path")
	}
	if filePath != "" {
		absP := filePath
		if !filepath.IsAbs(absP) {
			absP = filepath.Join(cwd, absP)
		}
		absP = resolveRealPath(absP)
		prefix := strings.TrimRight(repoRoot, string(filepath.Separator)) + string(filepath.Separator)
		if strings.HasPrefix(absP, prefix) {
			if relP, err := filepath.Rel(repoRoot, absP); err == nil && !strings.HasPrefix(relP, "..") {
				touched := getMap(session, "touched_files")
				if touched == nil {
					touched = map[string]any{}
					session["touched_files"] = touched
				}
				entry := getMap(touched, relP)
				if entry == nil {
					entry = map[string]any{"reads": 0, "line_ranges": []any{}, "edited": false}
					touched[relP] = entry
				}
				if strings.Contains(tLower, "edit") || strings.Contains(tLower, "write") || strings.Contains(tLower, "patch") || strings.Contains(tLower, "replace") {
					entry["edited"] = true
				} else {
					entry["reads"] = getInt(entry, "reads") + 1
					sLine := toolInput["StartLine"]
					if sLine == nil {
						sLine = toolInput["offset"]
					}
					eLine := toolInput["EndLine"]
					if eLine == nil {
						eLine = toolInput["limit"]
					}
					if sLine != nil {
						rng := fmt.Sprintf("%v", sLine)
						if eLine != nil {
							rng = fmt.Sprintf("%v-%v", sLine, eLine)
						}
						existing := getStringSlice(entry, "line_ranges")
						found := false
						for _, r := range existing {
							if r == rng {
								found = true
								break
							}
						}
						if !found && len(existing) < 6 {
							existing = append(existing, rng)
							entry["line_ranges"] = existing
						}
					}
				}
			}
		}
	}

	if tLower == "bash" || tLower == "run_command" || tLower == "shell" || tLower == "exec_command" {
		rawCmd := getString(toolInput, "command")
		if rawCmd == "" {
			rawCmd = getString(toolInput, "CommandLine")
		}
		cleaned := SanitizeCommand(rawCmd)
		if cleaned == "" {
			return
		}
		errText := getString(toolOutput, "stderr")
		if errText == "" {
			errText = getString(toolOutput, "error")
		}
		var exitCode int
		if _, ok := getFloatOK(toolOutput, "exit_code"); ok {
			exitCode = getInt(toolOutput, "exit_code")
		} else if errText != "" {
			exitCode = 1
		}

		errLines := strings.Split(errText, "\n")
		if len(errLines) > 10 {
			errLines = errLines[len(errLines)-10:]
		}
		tail := []string{}
		for _, ln := range errLines {
			if strings.TrimSpace(ln) != "" {
				tail = append(tail, truncateRunes(ln, 200))
			}
		}

		ts := time.Now().Format(time.RFC3339)
		if IsCheckCommand(cleaned) {
			treeSHA, _ := ComputeWorkspaceTreeDigest(repoRoot, "")
			receipts := getMapSlice(session, "check_receipts")
			receipts = append(receipts, map[string]any{
				"cmd":               cleaned,
				"exit_code":         exitCode,
				"timestamp":         ts,
				"input_tree_sha256": treeSHA,
				"stderr_tail":       tail,
			})
			if len(receipts) > 20 {
				receipts = receipts[len(receipts)-20:]
			}
			session["check_receipts"] = receipts
		} else if exitCode != 0 {
			failed := getMapSlice(session, "failed_commands")
			failed = append(failed, map[string]any{
				"cmd":         cleaned,
				"exit_code":   exitCode,
				"timestamp":   ts,
				"stderr_tail": tail,
			})
			if len(failed) > 15 {
				failed = failed[len(failed)-15:]
			}
			session["failed_commands"] = failed
		}
	}
}

type ThresholdCheck struct {
	WarnReason string
	// WarnLimit は、警告と同じ指標で、どこまで進むとロックするかと残りを言う (警告の文面に使う)。
	WarnLimit      string
	SoftLockReason string
	HardLockReason string
}

func effectiveHardLockBounds(th ThresholdsConfig) (float64, int) {
	hardPct := th.HardLockCtxPct
	if hardPct < th.LockCtxPct {
		hardPct = th.LockCtxPct
	}
	hardToks := th.HardLockCtxTokens
	if hardToks < th.LockCtxTokens {
		hardToks = th.LockCtxTokens
	}
	return hardPct, hardToks
}

func canDeliverNotice(harness, event string) bool {
	if harness == "agy" {
		return event == "pre_invocation"
	}
	return event == "user_prompt" || event == "post_tool"
}

func hasNotice(delivered []string, key string) bool {
	for _, n := range delivered {
		if n == key {
			return true
		}
	}
	return false
}

func removeNotice(delivered []string, key string) []string {
	out := make([]string, 0, len(delivered))
	for _, n := range delivered {
		if n != key {
			out = append(out, n)
		}
	}
	return out
}

func checkThresholds(session map[string]any, cfg Config) ThresholdCheck {
	th := cfg.Thresholds
	extended := getBool(session, "extended")

	ctxPct, hasPct := getFloatOK(session, "ctx_pct")
	ctxTokens := getInt(session, "ctx_tokens")
	activeSec := getFloat(session, "active_seconds")
	activeMin := activeSec / 60.0
	toolCalls := getInt(session, "tool_calls")

	maxCompactions := th.MaxCompactions
	if maxCompactions < 0 {
		maxCompactions = 0
	}
	compactionCount := sessionCompactionCount(session)
	// ctx_pct と ctx_tokens は最後の周 (圧縮の回数が上限に達した後) だけで見る。それより前の周は、ハーネスの自動の
	// 圧縮まで進ませる。目的は、圧縮を重ねて長くなったセッションが、過去の会話から文脈を拾って汚れるのを防ぐこと。
	isFinalLap := !th.LockOnCompaction || compactionCount >= maxCompactions

	lockActiveMin := th.LockActiveMinutes
	lockTools := th.LockToolCalls
	if extended {
		lockActiveMin += th.ExtendActiveMinutes
		lockTools += th.ExtendToolCalls
	}
	hardPct, hardToks := effectiveHardLockBounds(th)

	var res ThresholdCheck

	// HARD LOCK checks (immediate stop even mid-turn; never extended)
	if th.LockOnCompaction && compactionCount > maxCompactions {
		if maxCompactions == 0 {
			res.HardLockReason = "compaction_detected"
		} else {
			res.HardLockReason = fmt.Sprintf("compaction_detected (%d>%d)", compactionCount, maxCompactions)
		}
	} else if isFinalLap && hasPct && ctxPct >= hardPct {
		res.HardLockReason = fmt.Sprintf("hard_ctx_pct=%.1f%%>=%.0f%%", ctxPct, hardPct)
	} else if isFinalLap && ctxTokens >= hardToks {
		res.HardLockReason = fmt.Sprintf("hard_ctx_tokens=%d>=%d", ctxTokens, hardToks)
	} else if getString(session, "state") == "DRAINING" {
		usedDrainTools := toolCalls - getInt(session, "drain_started_tool_calls")
		usedDrainMin := (activeSec - getFloat(session, "drain_started_active_seconds")) / 60.0
		if th.DrainMaxToolCalls > 0 && usedDrainTools >= th.DrainMaxToolCalls {
			res.HardLockReason = fmt.Sprintf("drain_tool_calls=+%d>=+%d", usedDrainTools, th.DrainMaxToolCalls)
		} else if th.DrainMaxActiveMinutes > 0 && usedDrainMin >= th.DrainMaxActiveMinutes {
			res.HardLockReason = fmt.Sprintf("drain_active_min=+%.1fm>=+%.0fm", usedDrainMin, th.DrainMaxActiveMinutes)
		}
	}

	// SOFT LOCK checks (trigger DRAINING mid-turn; lock at turn boundary/Stop)
	if isFinalLap && hasPct && ctxPct >= th.LockCtxPct {
		res.SoftLockReason = fmt.Sprintf("ctx_pct=%.1f%%>=%.0f%%", ctxPct, th.LockCtxPct)
	} else if isFinalLap && ctxTokens >= th.LockCtxTokens {
		res.SoftLockReason = fmt.Sprintf("ctx_tokens=%d>=%d", ctxTokens, th.LockCtxTokens)
	} else if activeMin >= lockActiveMin {
		res.SoftLockReason = fmt.Sprintf("active_min=%.1f>=%.0fm", activeMin, lockActiveMin)
	} else if toolCalls >= lockTools {
		res.SoftLockReason = fmt.Sprintf("tool_calls=%d>=%d", toolCalls, lockTools)
	}

	// WARN checks
	if isFinalLap && hasPct && ctxPct >= th.WarnCtxPct {
		res.WarnReason = fmt.Sprintf("ctx_pct=%.1f%%>=%.0f%%", ctxPct, th.WarnCtxPct)
		res.WarnLimit = fmt.Sprintf("ctx_pct が %.0f%% でロック (残り %.1f ポイント。最後の周なので、次の圧縮はできない)", th.LockCtxPct, th.LockCtxPct-ctxPct)
	} else if isFinalLap && ctxTokens >= th.WarnCtxTokens {
		res.WarnReason = fmt.Sprintf("ctx_tokens=%d>=%d", ctxTokens, th.WarnCtxTokens)
		res.WarnLimit = fmt.Sprintf("ctx_tokens が %d でロック (残り %d。最後の周なので、次の圧縮はできない)", th.LockCtxTokens, th.LockCtxTokens-ctxTokens)
	} else if activeMin >= th.WarnActiveMinutes {
		res.WarnReason = fmt.Sprintf("active_min=%.1f>=%.0fm", activeMin, th.WarnActiveMinutes)
		res.WarnLimit = fmt.Sprintf("稼働 %.0f 分でロック (残り %.1f 分)", lockActiveMin, lockActiveMin-activeMin)
	} else if toolCalls >= th.WarnToolCalls {
		res.WarnReason = fmt.Sprintf("tool_calls=%d>=%d", toolCalls, th.WarnToolCalls)
		res.WarnLimit = fmt.Sprintf("ツール呼び出し %d 回でロック (残り %d 回)", lockTools, lockTools-toolCalls)
	}

	return res
}

func isContextLimitReason(reason string) bool {
	return strings.HasPrefix(reason, "ctx_tokens=") ||
		strings.HasPrefix(reason, "hard_ctx_tokens=") ||
		strings.HasPrefix(reason, "ctx_pct=") ||
		strings.HasPrefix(reason, "hard_ctx_pct=")
}

func tryRecoverFromCompaction(session map[string]any, cfg Config, compactionRecorded bool) bool {
	state := getString(session, "state")
	if state != "LOCKED" && state != "DRAINING" && state != "HANDOFF_READY" {
		return false
	}
	reason := getString(session, "lock_reason")
	if reason == "" {
		reason = getString(session, "drain_reason")
	}
	if reason == "" {
		reason = getString(session, "handoff_reason")
	}
	if !isContextLimitReason(reason) {
		return false
	}
	maxCompactions := cfg.Thresholds.MaxCompactions
	if maxCompactions < 0 {
		maxCompactions = 0
	}
	cmpCount := sessionCompactionCount(session)
	if cfg.Thresholds.LockOnCompaction && cmpCount > maxCompactions {
		return false
	}
	if !compactionRecorded && !getBool(session, "compact_pending_recovery") {
		return false
	}
	tc := checkThresholds(session, cfg)
	if tc.HardLockReason != "" || tc.SoftLockReason != "" {
		return false
	}
	if tc.WarnReason != "" {
		session["state"] = "WARNED"
	} else {
		session["state"] = "ACTIVE"
	}
	delete(session, "lock_reason")
	delete(session, "drain_reason")
	delete(session, "drain_started_at")
	delete(session, "drain_started_active_seconds")
	delete(session, "drain_started_tool_calls")
	delete(session, "handoff_reason")
	delete(session, "compact_pending_recovery")
	delivered := getStringSlice(session, "delivered_notices")
	delivered = removeNotice(delivered, "DRAIN")
	delivered = removeNotice(delivered, "HANDOFF")
	session["delivered_notices"] = delivered
	return true
}

func saveHandoffForSession(session map[string]any, ev NormalizedEvent, reason string, recordMetric bool) string {
	handoff, savedPath, err := GenerateHandoff(session, reason)
	hid := getString(handoff, "handoff_id")
	session["handoff_path"] = savedPath
	session["handoff_id"] = hid
	if err == nil && hid != "" {
		repoRoot := getString(session, "repo_root")
		branch := getString(session, "branch")
		if repoRoot == "" {
			cwd := getString(session, "cwd")
			if cwd == "" {
				cwd, _ = os.Getwd()
			}
			repoRoot, branch = ResolveRepoInfo(cwd)
		}
		_ = MarkPendingAutoResume(repoRoot, branch, hid, savedPath, ev.Harness, ev.SessionID, reason)
	}
	if recordMetric {
		_ = AppendMetric(map[string]any{
			"timestamp":        time.Now().Format(time.RFC3339),
			"harness":          ev.Harness,
			"session_id":       ev.SessionID,
			"stop_reason":      reason,
			"peak_ctx_tokens":  getInt(session, "max_seen_ctx_tokens"),
			"ctx_pct":          session["ctx_pct"],
			"active_min":       math.Round((getFloat(session, "active_seconds")/60.0)*10.0) / 10.0,
			"tool_calls":       getInt(session, "tool_calls"),
			"compaction_count": sessionCompactionCount(session),
			"extended":         getBool(session, "extended"),
			"handoff_id":       getString(handoff, "handoff_id"),
		})
	}
	return savedPath
}

func lockSessionWithHandoff(session map[string]any, ev NormalizedEvent, lockReason string) string {
	session["state"] = "LOCKED"
	session["lock_reason"] = lockReason
	return saveHandoffForSession(session, ev, lockReason, true)
}

func HandleNormalizedEvent(ev NormalizedEvent) HookDecision {
	if isAuditorProcess() {
		if ev.Event == "pre_tool" {
			tLow := strings.ToLower(ev.ToolName)
			for _, kw := range []string{"bash", "command", "write", "edit", "patch", "delete", "mcp", "subagent"} {
				if strings.Contains(tLow, kw) {
					return HookDecision{Action: "deny", Reason: "ctxguard auditor: write/shell tools are disabled.", State: "AUDITOR"}
				}
			}
		}
		return HookDecision{Action: "allow", State: "AUDITOR"}
	}

	cfg := LoadConfig()
	now := float64(time.Now().UnixNano()) / 1e9
	spath := SessionPath(ev.Harness, ev.SessionID)
	decision := HookDecision{Action: "allow", State: "ACTIVE"}

	err := LockedJSON(spath, func(session map[string]any) error {
		if len(session) == 0 {
			cwd := ev.Cwd
			if cwd == "" {
				cwd, _ = os.Getwd()
			}
			repoRoot, branch := ResolveRepoInfo(cwd)
			baseCommit, _ := runGit(repoRoot, []string{"rev-parse", "HEAD"}, 5*time.Second)
			session["harness"] = ev.Harness
			session["session_id"] = ev.SessionID
			session["state"] = "ACTIVE"
			session["cwd"] = cwd
			session["repo_root"] = repoRoot
			session["branch"] = branch
			session["started_at"] = now
			session["last_event_at"] = now
			session["active_seconds"] = 0.0
			session["tool_calls"] = 0
			session["ctx_tokens"] = 0
			session["max_seen_ctx_tokens"] = 0
			session["lap_max_ctx_tokens"] = 0
			session["ctx_pct"] = nil
			session["compaction_detected"] = false
			session["compaction_count"] = 0
			session["last_compaction_at"] = 0.0
			session["extended"] = false
			session["delivered_notices"] = []string{}
			session["user_inputs"] = []map[string]any{}
			session["touched_files"] = map[string]any{}
			session["check_receipts"] = []map[string]any{}
			session["failed_commands"] = []map[string]any{}
			session["running_external_jobs"] = []map[string]any{}
			session["allow_history_read_until"] = 0.0
			session["handoff_path"] = nil
			session["base_commit"] = baseCommit
		} else if ev.Cwd != "" {
			session["cwd"] = ev.Cwd
		}

		// Update active time with gap cap
		gapCap := cfg.Thresholds.ActiveGapCapSeconds
		lastTS := getFloat(session, "last_event_at")
		if lastTS == 0 {
			lastTS = now
		}
		delta := now - lastTS
		if delta < 0 {
			delta = 0
		}
		if delta > gapCap {
			delta = gapCap
		}
		session["active_seconds"] = math.Round((getFloat(session, "active_seconds")+delta)*100.0) / 100.0
		session["last_event_at"] = now

		compactionRecorded := updateTranscriptUsage(ev.Harness, session, ev.TranscriptPath, now, cfg.Thresholds.CompactionDebounceSeconds)
		refreshStatuslineUsage(ev.Harness, ev.SessionID, session)

		// Capture explicit user prompt & /reflect|/automate-me exemption
		if (ev.Event == "user_prompt" || ev.Event == "pre_invocation") && ev.PromptText != "" {
			cleanPrompt := strings.TrimSpace(ev.PromptText)
			if cleanPrompt != "" {
				inputs := getMapSlice(session, "user_inputs")
				if len(inputs) == 0 || getString(inputs[len(inputs)-1], "raw_text") != cleanPrompt {
					inputs = append(inputs, map[string]any{
						"timestamp": time.Now().Format(time.RFC3339),
						"raw_text":  truncateRunes(cleanPrompt, 4000),
					})
					if len(inputs) > 40 {
						// Preserve initial requirement + latest 39 turns so late corrections are never dropped
						trimmed := make([]map[string]any, 0, 40)
						trimmed = append(trimmed, inputs[0])
						trimmed = append(trimmed, inputs[len(inputs)-39:]...)
						inputs = trimmed
					}
					session["user_inputs"] = inputs
				}

				skills := cfg.HistoryBlock.ExplicitSkills
				if len(skills) == 0 {
					skills = []string{"reflect", "automate-me"}
				}
				escaped := make([]string, len(skills))
				for i, s := range skills {
					escaped[i] = regexp.QuoteMeta(s)
				}
				pat := regexp.MustCompile(`(?:^|\s)(?:/|\$)(?:` + strings.Join(escaped, "|") + `)\b`)
				if pat.MatchString(cleanPrompt) {
					ttl := cfg.HistoryBlock.ExplicitSkillTTLSeconds
					if ttl <= 0 {
						ttl = 1200
					}
					session["allow_history_read_until"] = now + ttl
				}
			}
		}

		// Allow PreCompact recovery when a context-locked session still has compaction budget left
		if ev.Event == "pre_compact" {
			if getString(session, "state") == "LOCKED" && isContextLimitReason(getString(session, "lock_reason")) {
				maxCmp := cfg.Thresholds.MaxCompactions
				if maxCmp < 0 {
					maxCmp = 0
				}
				if !cfg.Thresholds.LockOnCompaction || sessionCompactionCount(session) < maxCmp {
					session["compact_pending_recovery"] = true
				}
			}
			if recordCompactionEvent(session, now, cfg.Thresholds.CompactionDebounceSeconds, getInt(session, "ctx_tokens")) {
				compactionRecorded = true
			}
		}

		if ev.Event == "post_tool" {
			session["tool_calls"] = getInt(session, "tool_calls") + 1
			recordPostToolTelemetry(session, ev)
		}

		// Auto-recover from context-limit lock/drain/handoff after a successful compaction drops tokens below threshold
		tryRecoverFromCompaction(session, cfg, compactionRecorded)

		// Auto-inject fresh unconsumed handoff on SessionStart (e.g. after /clear or new conversation)
		if ev.Event == "session_start" && cfg.Handoff.AutoResumeOnSessionStart {
			src := strings.ToLower(strings.TrimSpace(ev.SessionSource))
			if src != "compact" && src != "resume" {
				repoRoot := getString(session, "repo_root")
				branch := getString(session, "branch")
				if repoRoot == "" {
					cwd := getString(session, "cwd")
					if cwd == "" {
						cwd, _ = os.Getwd()
					}
					repoRoot, branch = ResolveRepoInfo(cwd)
				}
				if hf, hid, ok := ConsumePendingAutoResume(repoRoot, branch, ev.Harness, ev.SessionID, cfg.Handoff.AutoResumeTTLMinutes, now); ok {
					md := RenderResumeMarkdown(hf)
					maxChars := cfg.Handoff.AutoResumeMaxChars
					if maxChars <= 0 {
						maxChars = 8000
					}
					if len([]rune(md)) > maxChars {
						md = truncateRunes(md, maxChars) + "\n\n... (truncated; run `ctxguard resume` for full sheet)"
					}
					notice := "[ctxguard AUTO-RESUME] 直前のセッションで保存されたクリーン引き継ぎ事実シートを自動読み込みしました。以下の客観事実と実コードからゼロベースで作業を引き継いでください。\n\n" + md
					userMD := fmt.Sprintf("🔄 **ctxguard auto-resume**: 直前の引き継ぎ (`%s`) を自動読み込みしました。このまま続きの指示を入力できます。", hid)
					session["resumed_from_handoff_id"] = hid
					decision = HookDecision{
						Action:       "warn_once",
						SystemNotice: notice,
						UserMarkdown: userMD,
						State:        getString(session, "state"),
					}
					return nil
				}
			}
		}

		isEnforceLock := cfg.Thresholds.Enforcement == "lock" && !getBool(session, "lock_bypassed")

		// Always enforce history block & self-bypass prevention on pre_tool even in warn/unlocked mode
		if ev.Event == "pre_tool" && !isEnforceLock {
			if denial := checkHistoryBlock(ev.SessionID, session, ev.ToolInput, cfg, now); denial != "" {
				decision = HookDecision{Action: "deny", Reason: denial, State: getString(session, "state")}
				return nil
			}
		}

		// Soft enforcement mode (default) or explicitly unlocked session:
		// never hard-block prompts/tools on TTL limits; instead auto-save fresh handoffs and warn once.
		if !isEnforceLock {
			if getString(session, "state") == "LOCKED" {
				session["state"] = "HANDOFF_READY"
				if getString(session, "handoff_reason") == "" {
					session["handoff_reason"] = getString(session, "lock_reason")
				}
				delete(session, "lock_reason")
			}
			tc := checkThresholds(session, cfg)
			limitReason := tc.HardLockReason
			if limitReason == "" {
				limitReason = tc.SoftLockReason
			}
			isHandoffReady := getString(session, "state") == "HANDOFF_READY"
			if limitReason != "" || isHandoffReady {
				if limitReason == "" {
					limitReason = getString(session, "handoff_reason")
				}
				if limitReason == "" {
					limitReason = "limit_reached"
				}
				session["state"] = "HANDOFF_READY"
				session["handoff_reason"] = limitReason
				savedPath := getString(session, "handoff_path")
				needSave := savedPath == "" || !isHandoffReady || ev.Event == "stop"
				if needSave {
					recordMetric := !getBool(session, "handoff_metric_recorded")
					savedPath = saveHandoffForSession(session, ev, limitReason, recordMetric)
					if recordMetric {
						session["handoff_metric_recorded"] = true
					}
				}
				delivered := getStringSlice(session, "delivered_notices")
				if !hasNotice(delivered, "HANDOFF") && canDeliverNotice(ev.Harness, ev.Event) {
					delivered = append(delivered, "HANDOFF")
					session["delivered_notices"] = delivered
					notice := fmt.Sprintf("[ctxguard HANDOFF] セッション上限に到達しました (%s)。 機械ハンドオフを自動保存しました (%s)。 強制遮断は行いませんが、劣化防止のためキリの良いところで新セッションへ移り `/ctxguard-resume`（または `ctxguard resume`）で再開することを推奨します。",
						limitReason, savedPath)
					decision = HookDecision{Action: "warn_once", SystemNotice: notice, State: "HANDOFF_READY"}
					return nil
				}
				decision = HookDecision{Action: "allow", State: "HANDOFF_READY"}
				return nil
			}
		} else {
			// Hard enforcement mode ("lock")
			// Already LOCKED -> fail-closed unless PreCompact is executing an allowed context recovery
			if getString(session, "state") == "LOCKED" {
				if ev.Event == "pre_compact" && getBool(session, "compact_pending_recovery") {
					decision = HookDecision{Action: "allow", State: "LOCKED"}
					return nil
				}
				msg := fmt.Sprintf("ctxguard: セッション期限に到達したためロック済みです (%s)。 機械生成ハンドオフ: %s。 新しいセッションを起動し `ctxguard resume`（または別ターミナルから `ctxguard unlock`）で再開してください。",
					getString(session, "lock_reason"), getString(session, "handoff_path"))
				if ev.Event == "pre_tool" || ev.Event == "user_prompt" || ev.Event == "pre_invocation" || ev.Event == "pre_compact" {
					decision = HookDecision{Action: "deny", Reason: msg, State: "LOCKED"}
					return nil
				}
				decision = HookDecision{Action: "allow", State: "LOCKED"}
				return nil
			}

			tc := checkThresholds(session, cfg)
			isTurnStart := ev.Event == "user_prompt" || (ev.Event == "pre_invocation" && ev.InvocationNum == 0)
			isDraining := getString(session, "state") == "DRAINING"

			// Hard lock: immediate stop even mid-turn (compaction, hard token/pct ceiling, or drain safety valve)
			if tc.HardLockReason != "" {
				savedPath := lockSessionWithHandoff(session, ev, tc.HardLockReason)
				msg := fmt.Sprintf("ctxguard: 非常停止上限 (%s) に到達したためセッションをロックし、機械生成ハンドオフを保存しました (%s)。 新セッションで `ctxguard resume`（または別ターミナルから `ctxguard unlock`）を使ってください。",
					tc.HardLockReason, savedPath)
				if ev.Event == "pre_tool" || ev.Event == "user_prompt" || ev.Event == "pre_invocation" || ev.Event == "pre_compact" {
					decision = HookDecision{Action: "deny", Reason: msg, State: "LOCKED"}
					return nil
				}
				decision = HookDecision{Action: "allow", State: "LOCKED"}
				return nil
			}

			// Turn boundary lock: lock on new user turn or at Stop when soft limit reached / draining
			if (isTurnStart || ev.Event == "stop") && (tc.SoftLockReason != "" || isDraining) {
				lockReason := tc.SoftLockReason
				if lockReason == "" {
					lockReason = getString(session, "drain_reason")
				}
				if lockReason == "" {
					lockReason = "drain_complete"
				}
				savedPath := lockSessionWithHandoff(session, ev, lockReason)
				if isTurnStart {
					msg := fmt.Sprintf("ctxguard: 寿命上限 (%s) に到達したためセッションをロックし、機械生成ハンドオフを保存しました (%s)。 新セッションで `ctxguard resume`（または別ターミナルから `ctxguard unlock`）を使ってください。",
						lockReason, savedPath)
					decision = HookDecision{Action: "deny", Reason: msg, State: "LOCKED"}
					return nil
				}
				decision = HookDecision{Action: "allow", State: "LOCKED"}
				return nil
			}

			if ev.Event == "pre_tool" {
				if denial := checkHistoryBlock(ev.SessionID, session, ev.ToolInput, cfg, now); denial != "" {
					decision = HookDecision{Action: "deny", Reason: denial, State: getString(session, "state")}
					return nil
				}
			}

			// Mid-turn soft lock -> DRAINING (allow current turn to wrap up cleanly; lock on Stop/next turn)
			if tc.SoftLockReason != "" || isDraining {
				if !isDraining {
					session["state"] = "DRAINING"
					session["drain_reason"] = tc.SoftLockReason
					session["drain_started_at"] = now
					session["drain_started_active_seconds"] = getFloat(session, "active_seconds")
					session["drain_started_tool_calls"] = getInt(session, "tool_calls")
				}
				delivered := getStringSlice(session, "delivered_notices")
				if !hasNotice(delivered, "DRAIN") && canDeliverNotice(ev.Harness, ev.Event) {
					delivered = append(delivered, "DRAIN")
					session["delivered_notices"] = delivered
					drainReason := tc.SoftLockReason
					if drainReason == "" {
						drainReason = getString(session, "drain_reason")
					}
					remTools := cfg.Thresholds.DrainMaxToolCalls - (getInt(session, "tool_calls") - getInt(session, "drain_started_tool_calls"))
					if remTools < 0 {
						remTools = 0
					}
					remMin := cfg.Thresholds.DrainMaxActiveMinutes - ((getFloat(session, "active_seconds") - getFloat(session, "drain_started_active_seconds")) / 60.0)
					if remMin < 0 {
						remMin = 0
					}
					hardPct, hardToks := effectiveHardLockBounds(cfg.Thresholds)
					notice := fmt.Sprintf("[ctxguard DRAIN] セッション上限に到達しました (%s)。 新規タスクや大規模変更には着手せず、進行中の作業を整合する状態まで仕上げて検証・結果報告を行い、このターンを終了してください。 このターン終了時に自動ロック＋機械ハンドオフを保存します（着地猶予上限: 残り %d tool calls / %.0f分 / ハード上限 %.0f%%・%d tokens・Compaction時は即停止）。",
						drainReason, remTools, remMin, hardPct, hardToks)
					decision = HookDecision{Action: "warn_once", SystemNotice: notice, State: "DRAINING"}
					return nil
				}
				decision = HookDecision{Action: "allow", State: "DRAINING"}
				return nil
			}
		}

		tc := checkThresholds(session, cfg)

		// Compaction milestone notice (when compactions are allowed and recorded)
		compactionCount := sessionCompactionCount(session)
		maxCompactions := cfg.Thresholds.MaxCompactions
		if maxCompactions < 0 {
			maxCompactions = 0
		}
		if compactionCount > 0 && maxCompactions > 0 {
			cmpKey := fmt.Sprintf("COMPACT_%d", compactionCount)
			delivered := getStringSlice(session, "delivered_notices")
			if !hasNotice(delivered, cmpKey) && canDeliverNotice(ev.Harness, ev.Event) {
				delivered = append(delivered, cmpKey)
				session["delivered_notices"] = delivered
				var notice string
				if cfg.Thresholds.LockOnCompaction && compactionCount >= maxCompactions {
					session["state"] = "WARNED"
					notice = fmt.Sprintf("[ctxguard WARN] Compaction %d/%d を検知しました（最終周です）。 残りの作業を区切りよく着地させてください。 次の上限到達（ctx_pct %.0f%% / ctx_tokens %d / 次回 Compaction）で着地フェーズ・自動ロックへ移行します。",
						compactionCount, maxCompactions, cfg.Thresholds.LockCtxPct, cfg.Thresholds.LockCtxTokens)
				} else {
					notice = fmt.Sprintf("[ctxguard INFO] Compaction %d/%d を検知しました（残り許容 %d 回）。 圧縮により細かい制約が落ちやすいため、元の要件と実ファイルを確認しながら進めてください。",
						compactionCount, maxCompactions, maxCompactions-compactionCount)
				}
				decision = HookDecision{Action: "warn_once", SystemNotice: notice, State: getString(session, "state")}
				return nil
			}
		}

		if tc.WarnReason != "" {
			session["state"] = "WARNED"
			delivered := getStringSlice(session, "delivered_notices")
			if !hasNotice(delivered, "WARN") && canDeliverNotice(ev.Harness, ev.Event) {
				delivered = append(delivered, "WARN")
				session["delivered_notices"] = delivered
				notice := fmt.Sprintf("[ctxguard WARN] 警告の段階です (%s)。作業は続けられます。%s。圧縮は %d/%d 回。 新しい大きな変更を始める前に、区切る位置を決めてください。 ロックの条件に達すると着地フェーズに移り、ターンの終わりに自動でロックして引き継ぎを作ります。",
					tc.WarnReason, tc.WarnLimit, sessionCompactionCount(session), max(cfg.Thresholds.MaxCompactions, 0))
				decision = HookDecision{Action: "warn_once", SystemNotice: notice, State: "WARNED"}
				return nil
			}
		}

		decision = HookDecision{Action: "allow", State: getString(session, "state")}
		return nil
	})
	if err != nil {
		return HookDecision{Action: "allow", State: "ACTIVE"}
	}
	return decision
}
