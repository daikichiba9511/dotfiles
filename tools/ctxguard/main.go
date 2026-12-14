package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

func readStdinJSON(r io.Reader) map[string]any {
	raw, err := io.ReadAll(r)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]any{}
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil || data == nil {
		return map[string]any{}
	}
	return data
}

func pickSession(sessionRef, cwd string) (string, string, error) {
	if sessionRef != "" && strings.Contains(sessionRef, ":") {
		parts := strings.SplitN(sessionRef, ":", 2)
		return parts[0], parts[1], nil
	}
	sessions := ListSessions(cwd)
	if len(sessions) == 0 {
		sessions = ListSessions("")
	}
	if len(sessions) == 0 {
		return "", "", fmt.Errorf("ctxguard: 該当するセッションが見つかりません。")
	}
	if sessionRef != "" {
		for _, s := range sessions {
			sid := getString(s, "session_id")
			if sid == sessionRef || strings.HasPrefix(sid, sessionRef) {
				return getString(s, "harness"), sid, nil
			}
		}
		return "", "", fmt.Errorf("ctxguard: セッション '%s' が見つかりません。", sessionRef)
	}
	return getString(sessions[0], "harness"), getString(sessions[0], "session_id"), nil
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		printUsage(stdout)
		if len(args) == 0 {
			return 2
		}
		return 0
	}

	sub := args[0]
	rest := args[1:]

	switch sub {
	case "hook":
		if len(rest) < 2 {
			_, _ = fmt.Fprintln(stderr, "usage: ctxguard hook <codex|claude|agy> <event>")
			return 2
		}
		harness, event := rest[0], rest[1]
		payload := readStdinJSON(stdin)
		switch harness {
		case "codex":
			return runCodexHook(event, payload, stdout, stderr)
		case "claude":
			return runClaudeHook(event, payload, stdout, stderr)
		case "agy":
			return runAgyHook(event, payload, stdout)
		default:
			_, _ = fmt.Fprintf(stderr, "ctxguard: unknown harness %q\n", harness)
			return 2
		}

	case "statusline-tap":
		if len(rest) < 1 {
			return 0
		}
		harness := rest[0]
		payload := readStdinJSON(stdin)
		badge := ""
		switch harness {
		case "claude":
			badge = claudeStatuslineTap(payload)
		case "agy":
			badge = agyStatuslineTap(payload)
		}
		if badge != "" {
			_, _ = io.WriteString(stdout, badge)
		}
		return 0

	case "rereads":
		return runRereads(rest, stdout, stderr)

	case "status":
		all := false
		for _, a := range rest {
			if a == "--all" {
				all = true
			}
		}
		cwd := ""
		if !all {
			cwd, _ = os.Getwd()
		}
		sessions := ListSessions(cwd)
		if len(sessions) == 0 {
			_, _ = fmt.Fprintln(stdout, "No ctxguard sessions recorded.")
			return 0
		}
		limit := len(sessions)
		if limit > 15 {
			limit = 15
		}
		cfg := LoadConfig()
		for _, s := range sessions[:limit] {
			mins := getFloat(s, "active_seconds") / 60.0
			pct := "-"
			if p, ok := getFloatOK(s, "ctx_pct"); ok {
				pct = fmt.Sprintf("%g%%", p)
			}
			toks := getInt(s, "ctx_tokens")
			ext := ""
			if getBool(s, "extended") {
				ext = " [extended]"
			}
			_, _ = fmt.Fprintf(stdout, "%s:%s  state=%s%s  ctx=%s/%dtok  cmp=%d/%d  active=%.1fm  tools=%d  cwd=%s\n",
				getString(s, "harness"), getString(s, "session_id"), getString(s, "state"), ext,
				pct, toks, sessionCompactionCount(s), cfg.Thresholds.MaxCompactions, mins, getInt(s, "tool_calls"), getString(s, "cwd"))
		}
		return 0

	case "extend":
		sessionRef := parseFlagValue(rest, "--session")
		cwd, _ := os.Getwd()
		harness, sid, err := pickSession(sessionRef, cwd)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return 1
		}
		cfg := LoadConfig()
		th := cfg.Thresholds
		var errMsg string
		_ = LockedJSON(SessionPath(harness, sid), func(sess map[string]any) error {
			if len(sess) == 0 {
				errMsg = "ctxguard: セッション状態が存在しません。"
				return fmt.Errorf("abort")
			}
			if getString(sess, "state") == "LOCKED" {
				errMsg = "ctxguard: すでに LOCKED のセッションは延長できません。新セッションで `ctxguard resume` してください。"
				return fmt.Errorf("abort")
			}
			if getBool(sess, "extended") {
				errMsg = "ctxguard: このセッションはすでに1回延長済みです（再延長不可）。"
				return fmt.Errorf("abort")
			}
			sess["extended"] = true
			if getString(sess, "state") == "DRAINING" {
				tc := checkThresholds(sess, cfg)
				if tc.SoftLockReason == "" {
					if tc.WarnReason != "" {
						sess["state"] = "WARNED"
					} else {
						sess["state"] = "ACTIVE"
					}
					delete(sess, "drain_reason")
					delete(sess, "drain_started_at")
					delete(sess, "drain_started_active_seconds")
					delete(sess, "drain_started_tool_calls")
					sess["delivered_notices"] = removeNotice(getStringSlice(sess, "delivered_notices"), "DRAIN")
				}
			}

			lockPct := th.LockCtxPct
			lockToks := th.LockCtxTokens
			lockMin := th.LockActiveMinutes + th.ExtendActiveMinutes
			lockTools := th.LockToolCalls + th.ExtendToolCalls

			curPct, hasPct := getFloatOK(sess, "ctx_pct")
			curToks := getInt(sess, "ctx_tokens")
			curMin := getFloat(sess, "active_seconds") / 60.0
			curTools := getInt(sess, "tool_calls")

			pctStr := fmt.Sprintf("- / %.0f%%", lockPct)
			if hasPct {
				pctStr = fmt.Sprintf("%.1f%% left (%.1f/%.0f%%)", math.Max(0, lockPct-curPct), curPct, lockPct)
			}
			tokRem := lockToks - curToks
			if tokRem < 0 {
				tokRem = 0
			}
			toolRem := lockTools - curTools
			if toolRem < 0 {
				toolRem = 0
			}
			tokStr := fmt.Sprintf("%d left (%d/%d)", tokRem, curToks, lockToks)
			minStr := fmt.Sprintf("%.1fm left (%.1f/%.0fm)", math.Max(0, lockMin-curMin), curMin, lockMin)
			toolStr := fmt.Sprintf("%d left (%d/%d)", toolRem, curTools, lockTools)

			_, _ = fmt.Fprintf(stdout, "Extended %s:%s once: +%gm active time, +%d tool calls. (Context token cap and compaction lock remain enforced.)\n",
				harness, sid, th.ExtendActiveMinutes, th.ExtendToolCalls)
			_, _ = fmt.Fprintf(stdout, "Remaining until lock: ctx_pct=%s | ctx_tokens=%s | active=%s | tools=%s | compactions=%d/%d\n",
				pctStr, tokStr, minStr, toolStr, sessionCompactionCount(sess), th.MaxCompactions)
			return nil
		})
		if errMsg != "" {
			_, _ = fmt.Fprintln(stderr, errMsg)
			return 1
		}
		return 0

	case "unlock":
		sessionRef := parseFlagValue(rest, "--session")
		cwd, _ := os.Getwd()
		harness, sid, err := pickSession(sessionRef, cwd)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return 1
		}
		var errMsg string
		_ = LockedJSON(SessionPath(harness, sid), func(sess map[string]any) error {
			if len(sess) == 0 {
				errMsg = "ctxguard: セッション状態が存在しません。"
				return fmt.Errorf("abort")
			}
			prevState := getString(sess, "state")
			sess["state"] = "ACTIVE"
			sess["lock_bypassed"] = true
			delete(sess, "lock_reason")
			delete(sess, "drain_reason")
			delete(sess, "drain_started_at")
			delete(sess, "drain_started_active_seconds")
			delete(sess, "drain_started_tool_calls")
			delete(sess, "handoff_reason")
			delete(sess, "compact_pending_recovery")
			delivered := getStringSlice(sess, "delivered_notices")
			delivered = removeNotice(delivered, "DRAIN")
			delivered = removeNotice(delivered, "HANDOFF")
			sess["delivered_notices"] = delivered
			_, _ = fmt.Fprintf(stdout, "Unlocked %s:%s (was %s). TTL hard-lock is bypassed for this session; auto-handoff and history-block remain active.\n",
				harness, sid, prevState)
			return nil
		})
		if errMsg != "" {
			_, _ = fmt.Fprintln(stderr, errMsg)
			return 1
		}
		return 0

	case "allow-history":
		sessionRef := parseFlagValue(rest, "--session")
		ttlMin := 20
		if raw := parseFlagValue(rest, "--ttl-minutes"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				ttlMin = n
			}
		}
		cwd, _ := os.Getwd()
		harness, sid, err := pickSession(sessionRef, cwd)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return 1
		}
		var errMsg string
		_ = LockedJSON(SessionPath(harness, sid), func(sess map[string]any) error {
			if len(sess) == 0 {
				errMsg = "ctxguard: セッション状態が存在しません。"
				return fmt.Errorf("abort")
			}
			sess["allow_history_read_until"] = float64(time.Now().UnixNano())/1e9 + float64(ttlMin*60)
			_, _ = fmt.Fprintf(stdout, "Granted read-only history access for %s:%s for %d minutes.\n", harness, sid, ttlMin)
			return nil
		})
		if errMsg != "" {
			_, _ = fmt.Fprintln(stderr, errMsg)
			return 1
		}
		return 0

	case "handoff":
		sessionRef := parseFlagValue(rest, "--session")
		doLock := hasFlag(rest, "--lock")
		cwd, _ := os.Getwd()
		harness, sid, err := pickSession(sessionRef, cwd)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return 1
		}
		var errMsg string
		_ = LockedJSON(SessionPath(harness, sid), func(sess map[string]any) error {
			if len(sess) == 0 {
				errMsg = "ctxguard: セッション状態が存在しません。"
				return fmt.Errorf("abort")
			}
			hf, saved, herr := GenerateHandoff(sess, "manual_handoff")
			if herr != nil {
				errMsg = fmt.Sprintf("ctxguard: %v", herr)
				return herr
			}
			sess["handoff_path"] = saved
			hid := getString(hf, "handoff_id")
			sess["handoff_id"] = hid
			repoRoot := getString(sess, "repo_root")
			branch := getString(sess, "branch")
			if repoRoot == "" {
				repoRoot, branch = ResolveRepoInfo(cwd)
			}
			_ = MarkPendingAutoResume(repoRoot, branch, hid, saved, harness, sid, "manual_handoff")
			if doLock {
				sess["state"] = "LOCKED"
				sess["lock_reason"] = "manual_handoff"
			}
			_, _ = fmt.Fprintf(stdout, "Saved mechanical handoff: %s (%s)\n", saved, hid)
			return nil
		})
		if errMsg != "" {
			_, _ = fmt.Fprintln(stderr, errMsg)
			return 1
		}
		return 0

	case "resume":
		rawJSON := hasFlag(rest, "--raw-json")
		cwd, _ := os.Getwd()
		repoRoot, branch := ResolveRepoInfo(cwd)
		hf := LoadLatestHandoff(repoRoot, branch)
		if hf == nil {
			_, _ = fmt.Fprintf(stderr, "ctxguard: %s (%s) の引き継ぎが見つかりません。\n", repoRoot, branch)
			return 1
		}
		if rawJSON {
			b, _ := marshalJSONPretty(hf)
			_, _ = stdout.Write(b)
		} else {
			_, _ = io.WriteString(stdout, RenderResumeMarkdown(hf))
		}
		return 0

	case "check":
		cwd, _ := os.Getwd()
		opts := AuditOptions{
			Cwd:                 cwd,
			SourceHarness:       parseFlagValue(rest, "--source-harness"),
			AuditorHarness:      parseFlagValue(rest, "--auditor-harness"),
			AuditorModel:        parseFlagValue(rest, "--model"),
			ExplicitFiles:       parseMultiFlagValues(rest, "--files"),
			RequirementOverride: parseFlagValue(rest, "--requirement"),
			TestCmd:             parseFlagValue(rest, "--test-cmd"),
			DryRun:              hasFlag(rest, "--dry-run"),
		}
		verdict, err := RunDeliverableAudit(opts)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "ctxguard: %v\n", err)
			return 1
		}
		b, _ := marshalJSONPretty(verdict)
		_, _ = stdout.Write(b)
		if getString(verdict, "verdict") == "FAIL" {
			return 1
		}
		return 0

	case "job":
		pos, flags := splitPositionalAndFlags(rest, map[string]bool{"--status": true, "--session": true})
		if len(pos) < 2 {
			_, _ = fmt.Fprintln(stderr, "usage: ctxguard job <job_id> <artifact_path> [--status running] [--session <ref>]")
			return 2
		}
		jobID, artifactPath := pos[0], pos[1]
		status := flags["--status"]
		if status == "" {
			status = "running"
		}
		sessionRef := flags["--session"]
		cwd, _ := os.Getwd()
		harness, sid, err := pickSession(sessionRef, cwd)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return 1
		}
		var errMsg string
		_ = LockedJSON(SessionPath(harness, sid), func(sess map[string]any) error {
			if len(sess) == 0 {
				errMsg = "ctxguard: セッション状態が存在しません。"
				return fmt.Errorf("abort")
			}
			jobs := getMapSlice(sess, "running_external_jobs")
			entry := map[string]any{
				"job_id":        jobID,
				"artifact_path": artifactPath,
				"status":        status,
			}
			for i, existing := range jobs {
				if getString(existing, "job_id") == jobID {
					for k, v := range entry {
						existing[k] = v
					}
					jobs[i] = existing
					sess["running_external_jobs"] = jobs
					_, _ = fmt.Fprintf(stdout, "Updated external job %s (%s) on %s:%s.\n", jobID, status, harness, sid)
					return nil
				}
			}
			jobs = append(jobs, entry)
			sess["running_external_jobs"] = jobs
			_, _ = fmt.Fprintf(stdout, "Registered external job %s (%s) on %s:%s.\n", jobID, status, harness, sid)
			return nil
		})
		if errMsg != "" {
			_, _ = fmt.Fprintln(stderr, errMsg)
			return 1
		}
		return 0

	default:
		_, _ = fmt.Fprintf(stderr, "ctxguard: unknown subcommand %q\n", sub)
		printUsage(stderr)
		return 2
	}
}

func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name {
			return true
		}
	}
	return false
}

func parseFlagValue(args []string, name string) string {
	prefix := name + "="
	for i := 0; i < len(args); i++ {
		if args[i] == name && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(args[i], prefix) {
			return strings.TrimPrefix(args[i], prefix)
		}
	}
	return ""
}

func parseMultiFlagValues(args []string, name string) []string {
	var out []string
	prefix := name + "="
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], prefix) {
			out = append(out, strings.TrimPrefix(args[i], prefix))
			continue
		}
		if args[i] == name {
			for j := i + 1; j < len(args) && !strings.HasPrefix(args[j], "--"); j++ {
				out = append(out, args[j])
				i = j
			}
		}
	}
	return out
}

func splitPositionalAndFlags(args []string, valueFlags map[string]bool) ([]string, map[string]string) {
	var pos []string
	flags := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") {
			if eq := strings.IndexByte(a, '='); eq > 0 {
				flags[a[:eq]] = a[eq+1:]
				continue
			}
			if valueFlags[a] && i+1 < len(args) {
				flags[a] = args[i+1]
				i++
				continue
			}
			flags[a] = "true"
			continue
		}
		pos = append(pos, a)
	}
	return pos, flags
}

func printUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, `ctxguard - Cross-harness session TTL, clean handoff, and deliverable-only audit.

Usage:
  ctxguard hook <codex|claude|agy> <event>
  ctxguard statusline-tap <claude|agy>
  ctxguard status [--all]
  ctxguard rereads [--json]
  ctxguard extend [--session <ref>]
  ctxguard unlock [--session <ref>]
  ctxguard allow-history [--session <ref>] [--ttl-minutes 20]
  ctxguard handoff [--session <ref>] [--lock]
  ctxguard resume [--raw-json]
  ctxguard check [--source-harness ...] [--auditor-harness ...] [--model ...] [--files ...] [--requirement ...] [--test-cmd ...] [--dry-run]
  ctxguard job <job_id> <artifact_path> [--status running] [--session <ref>]`)
}

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
