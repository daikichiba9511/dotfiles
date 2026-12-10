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
	extendBypassRe = regexp.MustCompile(`\bctxguard\s+(?:extend|allow-history)\b`)
	shellWriteRe   = regexp.MustCompile(`(?:>>?|\b(?:rm|mv|cp|tee|sed\s+-i|perl\s+-i|chmod|chown|git\s+(?:commit|push|reset|checkout|apply))\b)`)
)

type HookDecision struct {
	Action       string // "allow" | "warn_once" | "deny"
	Reason       string
	SystemNotice string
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

func updateTranscriptUsage(harness string, session map[string]any, transcriptPath string) {
	if transcriptPath == "" && harness == "codex" {
		transcriptPath = getString(session, "transcript_path")
		if transcriptPath == "" {
			transcriptPath = findCodexTranscript(getString(session, "session_id"))
		}
	}
	if transcriptPath == "" {
		return
	}
	fi, err := os.Stat(transcriptPath)
	if err != nil || fi.IsDir() {
		return
	}

	session["transcript_path"] = transcriptPath
	offset := int64(getInt(session, "transcript_offset"))
	size := fi.Size()
	if size < offset {
		offset = 0
	}
	if size == offset {
		return
	}

	f, err := os.Open(transcriptPath)
	if err != nil {
		return
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return
	}
	chunk, err := io.ReadAll(f)
	if err != nil {
		return
	}
	newOffset := offset + int64(len(chunk))
	session["transcript_offset"] = newOffset
	prevCtx := getInt(session, "ctx_tokens")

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
					session["compaction_detected"] = true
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
							if curr > 0 {
								session["ctx_tokens"] = curr
								if curr > getInt(session, "max_seen_ctx_tokens") {
									session["max_seen_ctx_tokens"] = curr
								}
							}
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
				session["compaction_detected"] = true
			}
			if msg := getMap(obj, "message"); msg != nil {
				if u := getMap(msg, "usage"); u != nil {
					curr := getInt(u, "input_tokens") + getInt(u, "cache_creation_input_tokens") + getInt(u, "cache_read_input_tokens")
					if curr > 0 {
						session["ctx_tokens"] = curr
						if curr > getInt(session, "max_seen_ctx_tokens") {
							session["max_seen_ctx_tokens"] = curr
						}
					}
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
			if curr > 0 {
				session["ctx_tokens"] = curr
				if curr > getInt(session, "max_seen_ctx_tokens") {
					session["max_seen_ctx_tokens"] = curr
				}
			}
		}
	}

	currCtx := getInt(session, "ctx_tokens")
	maxSeen := getInt(session, "max_seen_ctx_tokens")
	if maxSeen >= 80000 && prevCtx >= 80000 && currCtx > 0 && currCtx < int(float64(maxSeen)*0.60) {
		session["compaction_detected"] = true
	}
}

func refreshStatuslineUsage(harness, sessionID string, session map[string]any) {
	cached := LoadStatuslineCache(harness, sessionID, 90.0)
	if cached == nil {
		return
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
		return "ctxguard: `ctxguard extend` / `allow-history` は人間が別ターミナルから直接実行してください。"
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

func recordPostToolTelemetry(session map[string]any, toolName string, toolInput, toolOutput map[string]any) {
	cwd := getString(session, "cwd")
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	repoRoot, _ := ResolveRepoInfo(cwd)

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

func checkThresholds(session map[string]any, cfg Config) (string, string) {
	th := cfg.Thresholds
	extended := getBool(session, "extended")

	ctxPct, hasPct := getFloatOK(session, "ctx_pct")
	ctxTokens := getInt(session, "ctx_tokens")
	activeMin := getFloat(session, "active_seconds") / 60.0
	toolCalls := getInt(session, "tool_calls")

	lockActiveMin := th.LockActiveMinutes
	lockTools := th.LockToolCalls
	if extended {
		lockActiveMin += th.ExtendActiveMinutes
		lockTools += th.ExtendToolCalls
	}

	// LOCK checks (token ceiling and compaction are NEVER extended)
	if th.LockOnCompaction && getBool(session, "compaction_detected") {
		return "", "compaction_detected"
	}
	if hasPct && ctxPct >= th.LockCtxPct {
		return "", fmt.Sprintf("ctx_pct=%.1f%%>=%.0f%%", ctxPct, th.LockCtxPct)
	}
	if ctxTokens >= th.LockCtxTokens {
		return "", fmt.Sprintf("ctx_tokens=%d>=%d", ctxTokens, th.LockCtxTokens)
	}
	if activeMin >= lockActiveMin {
		return "", fmt.Sprintf("active_min=%.1f>=%.0fm", activeMin, lockActiveMin)
	}
	if toolCalls >= lockTools {
		return "", fmt.Sprintf("tool_calls=%d>=%d", toolCalls, lockTools)
	}

	// WARN checks
	if hasPct && ctxPct >= th.WarnCtxPct {
		return fmt.Sprintf("ctx_pct=%.1f%%>=%.0f%%", ctxPct, th.WarnCtxPct), ""
	}
	if ctxTokens >= th.WarnCtxTokens {
		return fmt.Sprintf("ctx_tokens=%d>=%d", ctxTokens, th.WarnCtxTokens), ""
	}
	if activeMin >= th.WarnActiveMinutes {
		return fmt.Sprintf("active_min=%.1f>=%.0fm", activeMin, th.WarnActiveMinutes), ""
	}
	if toolCalls >= th.WarnToolCalls {
		return fmt.Sprintf("tool_calls=%d>=%d", toolCalls, th.WarnToolCalls), ""
	}

	return "", ""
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
			session["ctx_pct"] = nil
			session["compaction_detected"] = false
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

		updateTranscriptUsage(ev.Harness, session, ev.TranscriptPath)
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
					if len(inputs) > 20 {
						inputs = inputs[:20]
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

		if ev.Event == "pre_compact" {
			session["compaction_detected"] = true
		}

		if ev.Event == "post_tool" {
			session["tool_calls"] = getInt(session, "tool_calls") + 1
			recordPostToolTelemetry(session, ev.ToolName, ev.ToolInput, ev.ToolOutput)
		}

		// Already LOCKED -> fail-closed unconditionally
		if getString(session, "state") == "LOCKED" {
			msg := fmt.Sprintf("ctxguard: セッション期限に到達したためロック済みです (%s)。 機械生成ハンドオフ: %s。 新しいセッションを起動し `ctxguard resume`（および任意で `ctxguard check`）で再開してください。",
				getString(session, "lock_reason"), getString(session, "handoff_path"))
			if ev.Event == "pre_tool" || ev.Event == "user_prompt" || ev.Event == "pre_invocation" || ev.Event == "pre_compact" {
				decision = HookDecision{Action: "deny", Reason: msg, State: "LOCKED"}
				return nil
			}
			decision = HookDecision{Action: "allow", State: "LOCKED"}
			return nil
		}

		warnReason, lockReason := checkThresholds(session, cfg)
		if lockReason != "" {
			session["state"] = "LOCKED"
			session["lock_reason"] = lockReason
			handoff, savedPath, _ := GenerateHandoff(session, lockReason)
			session["handoff_path"] = savedPath
			session["handoff_id"] = getString(handoff, "handoff_id")
			_ = AppendMetric(map[string]any{
				"timestamp":       time.Now().Format(time.RFC3339),
				"harness":         ev.Harness,
				"session_id":      ev.SessionID,
				"stop_reason":     lockReason,
				"peak_ctx_tokens": getInt(session, "max_seen_ctx_tokens"),
				"ctx_pct":         session["ctx_pct"],
				"active_min":      math.Round((getFloat(session, "active_seconds")/60.0)*10.0) / 10.0,
				"tool_calls":      getInt(session, "tool_calls"),
				"extended":        getBool(session, "extended"),
				"handoff_id":      getString(handoff, "handoff_id"),
			})
			msg := fmt.Sprintf("ctxguard: 寿命上限 (%s) に到達したためセッションをロックし、機械生成ハンドオフを保存しました (%s)。 旧セッションでの継続・Compaction は禁止です。新セッションで `ctxguard resume`（監査は `ctxguard check`）を使ってください。",
				lockReason, savedPath)
			if ev.Event == "pre_tool" || ev.Event == "user_prompt" || ev.Event == "pre_invocation" || ev.Event == "pre_compact" {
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

		if warnReason != "" {
			session["state"] = "WARNED"
			delivered := getStringSlice(session, "delivered_notices")
			hasWarn := false
			for _, n := range delivered {
				if n == "WARN" {
					hasWarn = true
					break
				}
			}
			if !hasWarn && (ev.Event == "user_prompt" || ev.Event == "pre_invocation") {
				delivered = append(delivered, "WARN")
				session["delivered_notices"] = delivered
				notice := fmt.Sprintf("[ctxguard WARN] セッション上限に近づいています (%s)。 新しい大規模変更に着手せず、現在の作業を検証・区切りよく着地させてください。 上限到達時は自動ロック＋機械ハンドオフ生成となります。", warnReason)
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
