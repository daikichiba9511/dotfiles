package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	trivialPrintRe = regexp.MustCompile(`(?i)^\s*(?:echo|printf|cat\s*<<|true|:)\b`)
	checkCmdRe     = regexp.MustCompile(`(?i)\b(pytest|unittest|cargo\s+(?:test|check|clippy)|npm\s+(?:test|run\s+(?:test|lint|build|typecheck))|pnpm\s+(?:test|lint|build)|bun\s+test|go\s+test|ruff|mypy|pyright|tsc|eslint|biome|chezmoi\s+apply\s+--dry-run)\b`)

	excludedDeliverableDirs = map[string]bool{
		".git":         true,
		".claude":      true,
		".codex":       true,
		".gemini":      true,
		".cursor":      true,
		".ctxguard":    true,
		".herdr":       true,
		"__pycache__":  true,
		"node_modules": true,
		".venv":        true,
		"venv":         true,
	}

	excludedMemoPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(^|/)[^/]*PLAN[^/]*\.md$`),
		regexp.MustCompile(`(?i)(^|/)[^/]*HANDOFF[^/]*\.md$`),
		regexp.MustCompile(`(?i)(^|/)[^/]*NOTES[^/]*\.md$`),
		regexp.MustCompile(`(?i)(^|/)[^/]*SCRATCH[^/]*$`),
		regexp.MustCompile(`(?i)(^|/)[^/]*TODO[^/]*\.md$`),
		regexp.MustCompile(`(?i)\.log$`),
	}

	pueueStatusPriority = map[string]int{
		"running": 0,
		"paused":  1,
		"queued":  2,
		"stashed": 3,
	}
)

func StripShellComments(cmd string) string {
	var out strings.Builder
	inSingle := false
	inDouble := false
	escaped := false
	for _, ch := range cmd {
		if escaped {
			out.WriteRune(ch)
			escaped = false
			continue
		}
		if ch == '\\' && !inSingle {
			out.WriteRune(ch)
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			out.WriteRune(ch)
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			out.WriteRune(ch)
			continue
		}
		if ch == '#' && !inSingle && !inDouble {
			break
		}
		out.WriteRune(ch)
	}
	return strings.TrimSpace(out.String())
}

func SanitizeCommand(cmd string) string {
	cleaned := StripShellComments(cmd)
	if cleaned == "" || trivialPrintRe.MatchString(cleaned) {
		return ""
	}
	return truncateRunes(cleaned, 400)
}

func IsCheckCommand(cmd string) bool {
	return checkCmdRe.MatchString(cmd)
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func runGit(cwd string, args []string, timeout time.Duration) (string, bool) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	fullArgs := append([]string{"-C", cwd, "--no-optional-locks"}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

func ResolveRepoInfo(cwd string) (string, string) {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	info, err := os.Stat(cwd)
	if err != nil || !info.IsDir() {
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		return cwd, "no-git"
	}
	root, ok := runGit(cwd, []string{"rev-parse", "--show-toplevel"}, 5*time.Second)
	if !ok || root == "" {
		return resolveRealPath(cwd), "no-git"
	}
	branch, _ := runGit(root, []string{"branch", "--show-current"}, 5*time.Second)
	if branch == "" {
		branch = "detached"
	}
	return resolveRealPath(root), branch
}

func isTokenChar(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_' || b == '.' || b == '-'
}

func containsStandaloneToken(haystack, token string) bool {
	if haystack == "" || token == "" {
		return false
	}
	start := 0
	for {
		idx := strings.Index(haystack[start:], token)
		if idx < 0 {
			return false
		}
		pos := start + idx
		end := pos + len(token)
		leftOK := pos == 0 || !isTokenChar(haystack[pos-1])
		rightOK := end == len(haystack) || !isTokenChar(haystack[end])
		if leftOK && rightOK {
			return true
		}
		start = pos + 1
	}
}

func IsExcludedNonDeliverable(relPath, requirementsText string) bool {
	norm := strings.TrimLeft(strings.ReplaceAll(relPath, "\\", "/"), "./")
	parts := strings.Split(norm, "/")
	for _, p := range parts {
		if excludedDeliverableDirs[p] {
			return true
		}
	}
	for _, pat := range excludedMemoPatterns {
		if pat.MatchString(norm) {
			if requirementsText != "" {
				basename := parts[len(parts)-1]
				if containsStandaloneToken(requirementsText, norm) || containsStandaloneToken(requirementsText, basename) {
					return false
				}
			}
			return true
		}
	}
	return false
}

func ComputeWorkspaceTreeDigest(repoRoot, requirementsText string) (string, map[string]string) {
	info, err := os.Stat(repoRoot)
	if err != nil || !info.IsDir() {
		return "empty", map[string]string{}
	}
	// Preserve leading spaces on first line (runGit trims, so run status directly without TrimSpace on start).
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	statusBytes, _ := exec.CommandContext(ctx, "git", "-C", repoRoot, "--no-optional-locks", "status", "--porcelain", "-uall").Output()
	statusOut := strings.TrimRight(string(statusBytes), "\r\n")

	changedFiles := map[string]string{}
	h := sha256.New()
	head, ok := runGit(repoRoot, []string{"rev-parse", "HEAD"}, 5*time.Second)
	if !ok || head == "" {
		head = "no-head"
	}
	_, _ = fmt.Fprintf(h, "HEAD:%s\n", head)

	if statusOut != "" {
		for _, line := range strings.Split(statusOut, "\n") {
			if len(line) < 4 {
				continue
			}
			rel := strings.TrimSpace(line[3:])
			if parts := strings.SplitN(rel, " -> ", 2); len(parts) == 2 {
				rel = strings.TrimSpace(parts[1])
			}
			if IsExcludedNonDeliverable(rel, requirementsText) {
				continue
			}
			full := filepath.Join(repoRoot, rel)
			fi, err := os.Lstat(full)
			fileSHA := "deleted_or_nonfile"
			if err == nil && fi.Mode().IsRegular() {
				if data, rerr := os.ReadFile(full); rerr == nil {
					s := sha256.Sum256(data)
					fileSHA = hex.EncodeToString(s[:])
				} else {
					fileSHA = "unreadable"
				}
			}
			changedFiles[rel] = fileSHA
			_, _ = fmt.Fprintf(h, "%s:%s\n", rel, fileSHA)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), changedFiles
}

func CollectRepoState(repoRoot, baseCommit, requirementsText string) map[string]any {
	head, _ := runGit(repoRoot, []string{"rev-parse", "HEAD"}, 5*time.Second)
	branch, _ := runGit(repoRoot, []string{"branch", "--show-current"}, 5*time.Second)
	if branch == "" {
		branch = "detached"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	statusBytes, _ := exec.CommandContext(ctx, "git", "-C", repoRoot, "--no-optional-locks", "status", "--porcelain").Output()
	statusRaw := strings.TrimRight(string(statusBytes), "\r\n")

	statusLines := []string{}
	if statusRaw != "" {
		for _, ln := range strings.Split(statusRaw, "\n") {
			if len(ln) >= 4 && !IsExcludedNonDeliverable(strings.TrimSpace(ln[3:]), requirementsText) {
				statusLines = append(statusLines, ln)
			}
		}
	}
	if len(statusLines) > 80 {
		statusLines = statusLines[:80]
	}

	diffStat, _ := runGit(repoRoot, []string{"diff", "--stat"}, 5*time.Second)
	treeSHA, changedSHA := ComputeWorkspaceTreeDigest(repoRoot, requirementsText)
	if baseCommit == "" {
		baseCommit = head
	}
	return map[string]any{
		"repo_root":             repoRoot,
		"branch":                branch,
		"base_commit":           baseCommit,
		"head_commit":           head,
		"status_porcelain":      statusLines,
		"diff_stat":             truncateRunes(diffStat, 2000),
		"workspace_tree_sha256": treeSHA,
		"changed_files_sha256":  changedSHA,
	}
}

func isExecutableFile(p string) bool {
	if p == "" {
		return false
	}
	fi, err := os.Stat(p)
	if err != nil || fi.IsDir() {
		return false
	}
	return fi.Mode()&0o111 != 0
}

func findPueueBin() string {
	if override, exists := os.LookupEnv("CTXGUARD_PUEUE_BIN"); exists {
		if isExecutableFile(override) {
			return override
		}
		return ""
	}
	if found, err := exec.LookPath("pueue"); err == nil && isExecutableFile(found) {
		return found
	}
	home, _ := os.UserHomeDir()
	for _, cand := range []string{
		filepath.Join(home, ".cargo", "bin", "pueue"),
		filepath.Join(home, ".local", "bin", "pueue"),
	} {
		if isExecutableFile(cand) {
			return cand
		}
	}
	return ""
}

func normalizePueueStatus(raw any) (string, string) {
	switch v := raw.(type) {
	case string:
		low := strings.ToLower(strings.TrimSpace(v))
		if _, ok := pueueStatusPriority[low]; ok {
			return low, ""
		}
	case map[string]any:
		for k, inner := range v {
			low := strings.ToLower(strings.TrimSpace(k))
			if _, ok := pueueStatusPriority[low]; ok {
				enqueueAt := ""
				if m, ok := inner.(map[string]any); ok {
					enqueueAt = getString(m, "enqueue_at")
				}
				return low, enqueueAt
			}
			break
		}
	}
	return "", ""
}

func normalizePueueGroupStatus(raw any) string {
	m, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	switch st := m["status"].(type) {
	case string:
		return st
	case map[string]any:
		for k := range st {
			return k
		}
	}
	return ""
}

func pueueTaskLogArtifact(taskID string) string {
	base := expandUser(os.Getenv("XDG_DATA_HOME"))
	if base == "" {
		h, _ := os.UserHomeDir()
		base = filepath.Join(h, ".local", "share")
	}
	logPath := filepath.Join(base, "pueue", "task_logs", taskID+".log")
	if fi, err := os.Stat(logPath); err == nil && !fi.IsDir() {
		return logPath
	}
	return "pueue log " + taskID
}

func CollectPueueJobs(repoRoot string, cfg *Config) []map[string]any {
	var c Config
	if cfg != nil {
		c = *cfg
	} else {
		c = LoadConfig()
	}
	ext := c.ExternalJobs
	if !ext.PueueEnabled {
		return nil
	}
	pueueBin := findPueueBin()
	if pueueBin == "" {
		return nil
	}
	timeout := time.Duration(ext.PueueTimeoutSeconds * float64(time.Second))
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	maxTasks := ext.PueueMaxTasks
	if maxTasks < 1 {
		maxTasks = 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, pueueBin, "status", "--json", "status!=success status!=failed").Output()
	if err != nil || len(bytesTrimSpace(out)) == 0 {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil
	}
	tasks := getMap(payload, "tasks")
	if tasks == nil {
		return nil
	}
	groups := getMap(payload, "groups")
	normRepo := resolveRealPath(repoRoot)
	repoPrefix := strings.TrimRight(normRepo, string(filepath.Separator)) + string(filepath.Separator)

	type candidate struct {
		prio  int
		idNum int
		entry map[string]any
	}
	var discovered []candidate

	for tidKey, rawTask := range tasks {
		task, ok := rawTask.(map[string]any)
		if !ok {
			continue
		}
		statusName, enqueueAt := normalizePueueStatus(task["status"])
		if statusName == "" {
			continue
		}
		if statusName == "stashed" && (!ext.PueueIncludeScheduledStashed || enqueueAt == "") {
			continue
		}
		taskPath := getString(task, "path")
		if taskPath == "" {
			continue
		}
		normTask := resolveRealPath(taskPath)
		if normTask != normRepo && !strings.HasPrefix(normTask, repoPrefix) {
			continue
		}

		tidStr := tidKey
		if rawID, ok := task["id"]; ok && rawID != nil {
			if f, ok := rawID.(float64); ok {
				tidStr = strconv.Itoa(int(f))
			} else {
				tidStr = fmt.Sprintf("%v", rawID)
			}
		}
		tidNum, err := strconv.Atoi(tidStr)
		if err != nil {
			tidNum = -1
		}

		rawCmd := getString(task, "command")
		if rawCmd == "" {
			rawCmd = getString(task, "original_command")
		}
		cleanedCmd := SanitizeCommand(rawCmd)
		if cleanedCmd == "" {
			cleanedCmd = truncateRunes(StripShellComments(rawCmd), 400)
		}

		rawLabel := getString(task, "label")
		label := ""
		if rawLabel != "" {
			label = truncateRunes(strings.Join(strings.Fields(rawLabel), " "), 120)
		}

		group := getString(task, "group")
		if group == "" {
			group = "default"
		}
		groupStatus := ""
		if groups != nil {
			groupStatus = normalizePueueGroupStatus(groups[group])
		}

		var depsList []int
		for _, d := range getSlice(task, "dependencies") {
			if f, ok := d.(float64); ok {
				depsList = append(depsList, int(f))
			}
		}
		if len(depsList) > 10 {
			depsList = depsList[:10]
		}

		entry := map[string]any{
			"job_id":        "pueue:" + tidStr,
			"source":        "pueue",
			"status":        statusName,
			"artifact_path": pueueTaskLogArtifact(tidStr),
			"group":         group,
		}
		if groupStatus != "" {
			entry["group_status"] = groupStatus
		}
		if label != "" {
			entry["label"] = label
		}
		if cleanedCmd != "" {
			entry["command"] = cleanedCmd
		}
		if len(depsList) > 0 {
			entry["dependencies"] = depsList
		}
		if enqueueAt != "" {
			entry["enqueue_at"] = enqueueAt
		}
		if start := getString(task, "start"); start != "" {
			entry["started_at"] = start
		}

		discovered = append(discovered, candidate{
			prio:  pueueStatusPriority[statusName],
			idNum: tidNum,
			entry: entry,
		})
	}

	sort.Slice(discovered, func(i, j int) bool {
		if discovered[i].prio != discovered[j].prio {
			return discovered[i].prio < discovered[j].prio
		}
		return discovered[i].idNum > discovered[j].idNum
	})

	limit := len(discovered)
	if limit > maxTasks {
		limit = maxTasks
	}
	res := make([]map[string]any, 0, limit)
	for i := 0; i < limit; i++ {
		res = append(res, discovered[i].entry)
	}
	return res
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func mergeExternalJobs(manualJobs, pueueJobs []map[string]any) []map[string]any {
	merged := make([]map[string]any, 0, len(manualJobs)+len(pueueJobs))
	byID := map[string]int{}
	for _, mj := range manualJobs {
		cp := make(map[string]any, len(mj))
		for k, v := range mj {
			cp[k] = v
		}
		if jid := getString(cp, "job_id"); jid != "" {
			byID[jid] = len(merged)
		}
		merged = append(merged, cp)
	}
	for _, pj := range pueueJobs {
		jid := getString(pj, "job_id")
		if jid != "" {
			if idx, ok := byID[jid]; ok {
				existing := merged[idx]
				manualArtifact := getString(existing, "artifact_path")
				for k, v := range pj {
					existing[k] = v
				}
				if manualArtifact != "" {
					existing["artifact_path"] = manualArtifact
				}
				continue
			}
		}
		merged = append(merged, pj)
	}
	return merged
}

func GenerateHandoff(session map[string]any, stopReason string) (map[string]any, string, error) {
	cwd := getString(session, "cwd")
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	repoRoot, branch := ResolveRepoInfo(cwd)

	prior := LoadLatestHandoff(repoRoot, branch)
	var priorInputs []map[string]any
	chainDepth := 1
	if prior != nil && getString(session, "resumed_from_handoff_id") != "" && getString(session, "resumed_from_handoff_id") == getString(prior, "handoff_id") {
		priorInputs = getMapSlice(prior, "user_inputs")
		chainDepth = getInt(prior, "chain_depth") + 1
		if chainDepth < 2 {
			chainDepth = 2
		}
	}

	seenTexts := map[string]bool{}
	mergedInputs := make([]map[string]any, 0, len(priorInputs))
	for _, item := range priorInputs {
		mergedInputs = append(mergedInputs, item)
		seenTexts[getString(item, "raw_text")] = true
	}
	for _, item := range getMapSlice(session, "user_inputs") {
		txt := getString(item, "raw_text")
		if txt != "" && !seenTexts[txt] {
			mergedInputs = append(mergedInputs, item)
			seenTexts[txt] = true
		}
	}

	reqParts := make([]string, 0, len(mergedInputs))
	for _, item := range mergedInputs {
		reqParts = append(reqParts, getString(item, "raw_text"))
	}
	reqBlob := strings.Join(reqParts, "\n")
	repoState := CollectRepoState(repoRoot, getString(session, "base_commit"), reqBlob)
	currentTreeSHA := getString(repoState, "workspace_tree_sha256")

	// Touch map sorted by edits then read count
	type touchedItem struct {
		path       string
		reads      int
		lineRanges []string
		edited     bool
	}
	var touchedItems []touchedItem
	for p, rawMeta := range getMap(session, "touched_files") {
		if IsExcludedNonDeliverable(p, reqBlob) {
			continue
		}
		meta, _ := rawMeta.(map[string]any)
		ranges := getStringSlice(meta, "line_ranges")
		if len(ranges) > 6 {
			ranges = ranges[:6]
		}
		if ranges == nil {
			ranges = []string{}
		}
		touchedItems = append(touchedItems, touchedItem{
			path:       p,
			reads:      getInt(meta, "reads"),
			lineRanges: ranges,
			edited:     getBool(meta, "edited"),
		})
	}
	sort.Slice(touchedItems, func(i, j int) bool {
		if touchedItems[i].edited != touchedItems[j].edited {
			return touchedItems[i].edited
		}
		if touchedItems[i].reads != touchedItems[j].reads {
			return touchedItems[i].reads > touchedItems[j].reads
		}
		return touchedItems[i].path < touchedItems[j].path
	})
	if len(touchedItems) > 20 {
		touchedItems = touchedItems[:20]
	}
	touchedList := make([]map[string]any, 0, len(touchedItems))
	for _, t := range touchedItems {
		touchedList = append(touchedList, map[string]any{
			"path":        t.path,
			"reads":       t.reads,
			"line_ranges": t.lineRanges,
			"edited":      t.edited,
		})
	}

	// Mark stale check receipts
	rawChecks := getMapSlice(session, "check_receipts")
	if len(rawChecks) > 15 {
		rawChecks = rawChecks[len(rawChecks)-15:]
	}
	checkReceipts := make([]map[string]any, 0, len(rawChecks))
	for _, rec := range rawChecks {
		cp := make(map[string]any, len(rec)+1)
		for k, v := range rec {
			cp[k] = v
		}
		cp["stale"] = getString(rec, "input_tree_sha256") != currentTreeSHA
		checkReceipts = append(checkReceipts, cp)
	}

	failedCommands := getMapSlice(session, "failed_commands")
	if len(failedCommands) > 10 {
		failedCommands = failedCommands[len(failedCommands)-10:]
	}
	if failedCommands == nil {
		failedCommands = []map[string]any{}
	}

	manualJobs := getMapSlice(session, "running_external_jobs")
	pueueJobs := CollectPueueJobs(repoRoot, nil)
	runningJobs := mergeExternalJobs(manualJobs, pueueJobs)

	// Mechanical open items
	openItems := []map[string]any{}
	changedMap, _ := repoState["changed_files_sha256"].(map[string]string)
	if len(checkReceipts) == 0 && len(changedMap) > 0 {
		openItems = append(openItems, map[string]any{"kind": "UNVERIFIED_CHANGES", "detail": "changed_files_present_without_check_receipt"})
	} else if len(checkReceipts) > 0 {
		allStale := true
		for _, r := range checkReceipts {
			if !getBool(r, "stale") {
				allStale = false
				break
			}
		}
		if allStale {
			openItems = append(openItems, map[string]any{"kind": "STALE_CHECKS", "detail": "files_modified_after_last_check"})
		}
	}
	for _, r := range checkReceipts {
		if !getBool(r, "stale") && getInt(r, "exit_code") != 0 {
			openItems = append(openItems, map[string]any{
				"kind":      "FAILING_CHECK",
				"cmd":       getString(r, "cmd"),
				"exit_code": getInt(r, "exit_code"),
			})
		}
	}
	for _, job := range runningJobs {
		jstatus := strings.ToLower(getString(job, "status"))
		if jstatus == "running" {
			openItems = append(openItems, map[string]any{
				"kind":          "RUNNING_JOB",
				"job_id":        getString(job, "job_id"),
				"artifact_path": getString(job, "artifact_path"),
			})
		} else if jstatus == "queued" || jstatus == "paused" || jstatus == "stashed" {
			openItems = append(openItems, map[string]any{
				"kind":          "QUEUED_JOB",
				"job_id":        getString(job, "job_id"),
				"status":        jstatus,
				"artifact_path": getString(job, "artifact_path"),
			})
		}
	}

	now := time.Now()
	nowISO := now.Format(time.RFC3339)
	hSeed := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", now.UnixNano(), repoRoot)))
	handoffID := fmt.Sprintf("hf_%s_%s", now.Format("20060102_150405"), hex.EncodeToString(hSeed[:])[:6])

	harness := getString(session, "harness")
	if harness == "" {
		harness = "unknown"
	}
	sid := getString(session, "session_id")
	if sid == "" {
		sid = "unknown"
	}

	handoff := map[string]any{
		"schema_version":    1,
		"handoff_id":        handoffID,
		"created_at":        nowISO,
		"chain_depth":       chainDepth,
		"source_harness":    harness,
		"source_session_id": sid,
		"stop_reason":       stopReason,
		"user_inputs":       mergedInputs,
		"repo_state":        repoState,
		"touched_files":     touchedList,
		"command_ledger": map[string]any{
			"check_receipts":        checkReceipts,
			"failed_commands":       failedCommands,
			"running_external_jobs": runningJobs,
		},
		"open_items":    openItems,
		"audit_receipt": session["latest_audit_receipt"],
	}
	savedPath, err := SaveHandoff(repoRoot, branch, handoff)
	return handoff, savedPath, err
}

func formatDeps(raw any) string {
	switch d := raw.(type) {
	case []int:
		parts := make([]string, len(d))
		for i, v := range d {
			parts[i] = strconv.Itoa(v)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []any:
		parts := make([]string, 0, len(d))
		for _, v := range d {
			if f, ok := v.(float64); ok {
				parts = append(parts, strconv.Itoa(int(f)))
			} else if v != nil {
				parts = append(parts, fmt.Sprintf("%v", v))
			}
		}
		if len(parts) == 0 {
			return ""
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return ""
	}
}

func RenderResumeMarkdown(handoff map[string]any) string {
	lines := []string{
		fmt.Sprintf("# Clean Session Handoff (`%s`)", getString(handoff, "handoff_id")),
		"",
		"> この引き継ぎはホスト側で機械生成された客観事実のみを含みます。旧セッションの推測・方針・次アクション提案は一切含まれていません。実コードと以下の事実からゼロベースで判断してください。",
		"",
		"## 1. ユーザーの元要件（原文・未編集）",
	}

	userInputs := getMapSlice(handoff, "user_inputs")
	if len(userInputs) > 0 {
		for i, item := range userInputs {
			lines = append(lines, fmt.Sprintf("- **u%d** (%s): %s", i+1, getString(item, "timestamp"), getString(item, "raw_text")))
		}
	} else {
		lines = append(lines, "- （記録なし：ユーザーへ元要件を確認してください）")
	}

	rs := getMap(handoff, "repo_state")
	baseShort := truncateRunes(getString(rs, "base_commit"), 12)
	headShort := truncateRunes(getString(rs, "head_commit"), 12)
	treeShort := truncateRunes(getString(rs, "workspace_tree_sha256"), 12)
	chainDepth := getInt(handoff, "chain_depth")
	if chainDepth <= 0 {
		chainDepth = 1
	}
	lines = append(lines,
		"",
		"## 2. リポジトリ状態（採取時点スナップショット）",
		fmt.Sprintf("- Root: `%s` / Branch: `%s`", getString(rs, "repo_root"), getString(rs, "branch")),
		fmt.Sprintf("- Base: `%s` / HEAD: `%s` / Tree SHA: `%s`", baseShort, headShort, treeShort),
		fmt.Sprintf("- 停止理由: `%s` (chain_depth=%d)", getString(handoff, "stop_reason"), chainDepth),
	)
	statusLines := getStringSlice(rs, "status_porcelain")
	if len(statusLines) > 0 {
		lines = append(lines, "```text")
		limit := len(statusLines)
		if limit > 40 {
			limit = 40
		}
		lines = append(lines, statusLines[:limit]...)
		lines = append(lines, "```")
	}

	touched := getMapSlice(handoff, "touched_files")
	if len(touched) > 0 {
		lines = append(lines, "", "## 3. 参照・編集されたファイル（機械集計）")
		limit := len(touched)
		if limit > 15 {
			limit = 15
		}
		for _, t := range touched[:limit] {
			flag := fmt.Sprintf("read x%d", getInt(t, "reads"))
			if getBool(t, "edited") {
				flag = "edited"
			}
			ranges := getStringSlice(t, "line_ranges")
			rng := ""
			if len(ranges) > 0 {
				rng = " lines=" + strings.Join(ranges, ",")
			}
			lines = append(lines, fmt.Sprintf("- `%s` (%s%s)", getString(t, "path"), flag, rng))
		}
	}

	ledger := getMap(handoff, "command_ledger")
	checks := getMapSlice(ledger, "check_receipts")
	if len(checks) > 0 {
		lines = append(lines, "", "## 4. 検証コマンド実行記録")
		for _, c := range checks {
			freshness := "CURRENT"
			if getBool(c, "stale") {
				freshness = "STALE（実行後にファイル変更あり）"
			}
			ec := getInt(c, "exit_code")
			lines = append(lines, fmt.Sprintf("- `%s` -> exit `%d` [%s]", getString(c, "cmd"), ec, freshness))
			tail := getStringSlice(c, "stderr_tail")
			if len(tail) > 0 && ec != 0 {
				start := len(tail) - 2
				if start < 0 {
					start = 0
				}
				lines = append(lines, fmt.Sprintf("  - tail: `%s`", truncateRunes(strings.Join(tail[start:], " | "), 220)))
			}
		}
	}

	failed := getMapSlice(ledger, "failed_commands")
	if len(failed) > 0 {
		lines = append(lines, "", "## 5. 直近の非ゼロ終了コマンド（行き止まり事実）")
		start := len(failed) - 5
		if start < 0 {
			start = 0
		}
		for _, fcmd := range failed[start:] {
			lines = append(lines, fmt.Sprintf("- `%s` -> exit `%d`", getString(fcmd, "cmd"), getInt(fcmd, "exit_code")))
		}
	}

	jobs := getMapSlice(ledger, "running_external_jobs")
	if len(jobs) > 0 {
		lines = append(lines, "", "## 6. 継続中の外部ジョブ")
		for _, j := range jobs {
			parts := []string{
				fmt.Sprintf("`%s`", getString(j, "job_id")),
				fmt.Sprintf("status=`%s`", getString(j, "status")),
			}
			if grp := getString(j, "group"); grp != "" {
				if gstat := getString(j, "group_status"); gstat != "" && strings.ToLower(gstat) != "running" {
					grp = fmt.Sprintf("%s (%s)", grp, gstat)
				}
				parts = append(parts, fmt.Sprintf("group=`%s`", grp))
			}
			if lbl := getString(j, "label"); lbl != "" {
				parts = append(parts, fmt.Sprintf("label=`%s`", lbl))
			}
			if deps := formatDeps(j["dependencies"]); deps != "" {
				parts = append(parts, fmt.Sprintf("deps=`%s`", deps))
			}
			if enq := getString(j, "enqueue_at"); enq != "" {
				parts = append(parts, fmt.Sprintf("enqueue_at=`%s`", enq))
			}
			if art := getString(j, "artifact_path"); art != "" {
				parts = append(parts, fmt.Sprintf("artifact=`%s`", art))
			}
			lines = append(lines, "- "+strings.Join(parts, " "))
			if cmdStr := getString(j, "command"); cmdStr != "" {
				lines = append(lines, fmt.Sprintf("  - cmd: `%s`", truncateRunes(cmdStr, 180)))
			}
		}
	}

	openItems := getMapSlice(handoff, "open_items")
	if len(openItems) > 0 {
		lines = append(lines, "", "## 7. 機械判定された未完了状態")
		for _, oi := range openItems {
			detail := getString(oi, "detail")
			if detail == "" {
				detail = getString(oi, "cmd")
			}
			if detail == "" {
				detail = getString(oi, "job_id")
			}
			if getString(oi, "kind") == "QUEUED_JOB" && getString(oi, "status") != "" {
				detail = fmt.Sprintf("%s (%s)", detail, getString(oi, "status"))
			}
			lines = append(lines, fmt.Sprintf("- `%s`: %s", getString(oi, "kind"), detail))
		}
	}

	if audit := getMap(handoff, "audit_receipt"); audit != nil {
		lines = append(lines, "", fmt.Sprintf("## 8. 成果物限定・第三者チェック結果 (`%s`)", getString(audit, "verdict")))
		findings := getMapSlice(audit, "findings")
		if len(findings) == 0 {
			lines = append(lines, "- 指摘なし")
		} else {
			for _, fd := range findings {
				lines = append(lines, fmt.Sprintf("- [%s] `%s` (%s): %s",
					getString(fd, "code"),
					getString(fd, "location"),
					getString(fd, "requirement_ref"),
					getString(fd, "observed_fact"),
				))
			}
		}
	}

	return strings.Join(lines, "\n") + "\n"
}
