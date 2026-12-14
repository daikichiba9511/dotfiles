package main

import (
	"fmt"
	"io"
	"strings"
)

var (
	agyEventMap = map[string]string{
		"SessionStart":   "session_start",
		"PreInvocation":  "pre_invocation",
		"PostInvocation": "post_invocation",
		"PreToolUse":     "pre_tool",
		"PostToolUse":    "post_tool",
		"Stop":           "stop",
	}
	claudeEventMap = map[string]string{
		"SessionStart":     "session_start",
		"UserPromptSubmit": "user_prompt",
		"PreToolUse":       "pre_tool",
		"PostToolUse":      "post_tool",
		"PreCompact":       "pre_compact",
		"Stop":             "stop",
	}
	codexEventMap = map[string]string{
		"SessionStart":     "session_start",
		"UserPromptSubmit": "user_prompt",
		"PreToolUse":       "pre_tool",
		"PostToolUse":      "post_tool",
		"Stop":             "stop",
	}
)

func runAgyHook(eventName string, payload map[string]any, stdout io.Writer) int {
	normEvent, ok := agyEventMap[eventName]
	if !ok {
		normEvent = strings.ToLower(eventName)
	}
	sessionID := getString(payload, "conversationId")
	if sessionID == "" {
		sessionID = "unknown"
	}
	cwd := getString(payload, "cwd")
	if cwd == "" {
		if ws := getStringSlice(payload, "workspacePaths"); len(ws) > 0 {
			cwd = ws[0]
		}
	}
	transcriptPath := getString(payload, "transcriptPath")
	promptText := ""
	if normEvent == "pre_invocation" {
		if s, ok := payload["lastUserInput"].(string); ok {
			promptText = s
		}
	}

	toolCall := getMap(payload, "toolCall")
	toolName := getString(toolCall, "name")
	toolInput := getMap(toolCall, "args")
	if toolInput == nil {
		toolInput = map[string]any{}
	}
	toolOutput := map[string]any{}
	if normEvent == "post_tool" {
		errStr := getString(payload, "error")
		ec := 0
		if errStr != "" {
			ec = 1
		}
		toolOutput = map[string]any{"exit_code": ec, "error": errStr}
	}

	decision := HandleNormalizedEvent(NormalizedEvent{
		Harness:        "agy",
		Event:          normEvent,
		SessionID:      sessionID,
		Cwd:            cwd,
		TranscriptPath: transcriptPath,
		PromptText:     promptText,
		ToolName:       toolName,
		ToolInput:      toolInput,
		ToolOutput:     toolOutput,
		InvocationNum:  getInt(payload, "invocationNum"),
	})

	out := map[string]any{}
	switch normEvent {
	case "session_start":
		if decision.Action == "warn_once" && decision.SystemNotice != "" {
			meta := map[string]any{"source": "ctxguard"}
			if decision.UserMarkdown != "" {
				meta["user_markdown"] = decision.UserMarkdown
			}
			out = map[string]any{
				"injectSteps": []map[string]any{
					{
						"systemMessage": map[string]any{
							"systemMessage": decision.SystemNotice,
							"metadata":      meta,
						},
					},
				},
			}
		}
	case "pre_invocation":
		if decision.Action == "deny" {
			out = map[string]any{
				"injectSteps":         []map[string]any{{"errorMessage": map[string]any{"userMessage": decision.Reason}}},
				"terminationBehavior": "terminate",
			}
		} else if decision.Action == "warn_once" && decision.SystemNotice != "" {
			out = map[string]any{
				"injectSteps": []map[string]any{
					{
						"systemMessage": map[string]any{
							"systemMessage": decision.SystemNotice,
							"metadata":      map[string]any{"source": "ctxguard"},
						},
					},
				},
			}
		}
	case "pre_tool":
		if decision.Action == "deny" {
			out = map[string]any{"decision": "deny", "reason": decision.Reason}
		} else {
			out = map[string]any{"decision": "allow"}
		}
	case "stop":
		out = map[string]any{"decision": "allow"}
	}

	b, _ := marshalJSONCompact(out)
	_, _ = stdout.Write(append(b, '\n'))
	return 0
}

func agyStatuslineTap(payload map[string]any) string {
	sessionID := getString(payload, "conversation_id")
	if sessionID == "" {
		sessionID = getString(payload, "conversationId")
	}
	if sessionID == "" {
		sessionID = getString(payload, "session_id")
	}
	if ctxWin := getMap(payload, "context_window"); ctxWin != nil {
		if pct, ok := getFloatOK(ctxWin, "used_percentage"); ok && sessionID != "" {
			_ = WriteStatuslineCache("agy", sessionID, map[string]any{"used_percentage": pct})
		}
	}
	return formatStatuslineBadge("agy", sessionID)
}

func runClaudeHook(eventName string, payload map[string]any, stdout, stderr io.Writer) int {
	normEvent, ok := claudeEventMap[eventName]
	if !ok {
		normEvent = strings.ToLower(eventName)
	}
	sessionID := getString(payload, "session_id")
	if sessionID == "" {
		sessionID = "unknown"
	}
	cwd := getString(payload, "cwd")
	transcriptPath := getString(payload, "transcript_path")
	promptText, _ := payload["prompt"].(string)
	toolName := getString(payload, "tool_name")
	toolInput := getMap(payload, "tool_input")
	if toolInput == nil {
		toolInput = map[string]any{}
	}

	toolOutput := map[string]any{}
	switch resp := payload["tool_response"].(type) {
	case map[string]any:
		ec := 0
		if _, ok := getFloatOK(resp, "exit_code"); ok {
			ec = getInt(resp, "exit_code")
		} else if _, ok := getFloatOK(resp, "exitCode"); ok {
			ec = getInt(resp, "exitCode")
		}
		errStr := getString(resp, "stderr")
		if errStr == "" {
			errStr = getString(resp, "error")
		}
		toolOutput = map[string]any{"exit_code": ec, "stderr": errStr}
	case string:
		if strings.Contains(strings.ToLower(resp), "error") {
			toolOutput = map[string]any{"stderr": resp}
		} else {
			toolOutput = map[string]any{"stderr": ""}
		}
	}

	decision := HandleNormalizedEvent(NormalizedEvent{
		Harness:        "claude",
		ToolResponse:   payload["tool_response"],
		ToolUseID:      getString(payload, "tool_use_id"),
		Event:          normEvent,
		SessionID:      sessionID,
		Cwd:            cwd,
		TranscriptPath: transcriptPath,
		PromptText:     promptText,
		ToolName:       toolName,
		ToolInput:      toolInput,
		ToolOutput:     toolOutput,
		SessionSource:  getString(payload, "source"),
	})

	if decision.Action == "deny" {
		_, _ = fmt.Fprintln(stderr, decision.Reason)
		return 2
	}
	if decision.Action == "warn_once" && decision.SystemNotice != "" {
		if normEvent == "session_start" {
			b, _ := marshalJSONCompact(map[string]any{
				"hookSpecificOutput": map[string]any{
					"hookEventName":     "SessionStart",
					"additionalContext": decision.SystemNotice,
				},
			})
			_, _ = stdout.Write(append(b, '\n'))
			return 0
		}
		if normEvent == "user_prompt" {
			b, _ := marshalJSONCompact(map[string]any{
				"hookSpecificOutput": map[string]any{
					"hookEventName":     "UserPromptSubmit",
					"additionalContext": decision.SystemNotice,
				},
			})
			_, _ = stdout.Write(append(b, '\n'))
			return 0
		}
		if normEvent == "post_tool" {
			b, _ := marshalJSONCompact(map[string]any{
				"hookSpecificOutput": map[string]any{
					"hookEventName":     "PostToolUse",
					"additionalContext": decision.SystemNotice,
				},
			})
			_, _ = stdout.Write(append(b, '\n'))
			return 0
		}
	}
	return 0
}

func claudeStatuslineTap(payload map[string]any) string {
	sessionID := getString(payload, "session_id")
	if ctxWin := getMap(payload, "context_window"); ctxWin != nil {
		if pct, ok := getFloatOK(ctxWin, "used_percentage"); ok && sessionID != "" {
			_ = WriteStatuslineCache("claude", sessionID, map[string]any{"used_percentage": pct})
		}
	}
	return formatStatuslineBadge("claude", sessionID)
}

func runCodexHook(eventName string, payload map[string]any, stdout, stderr io.Writer) int {
	normEvent, ok := codexEventMap[eventName]
	if !ok {
		normEvent = strings.ToLower(eventName)
	}
	sessionID := getString(payload, "session_id")
	if sessionID == "" {
		sessionID = "unknown"
	}
	cwd := getString(payload, "cwd")
	transcriptPath := getString(payload, "transcript_path")
	promptText, _ := payload["prompt"].(string)
	toolName := getString(payload, "tool_name")
	toolInput := getMap(payload, "tool_input")
	if toolInput == nil {
		toolInput = map[string]any{}
	}
	toolOutput := getMap(payload, "tool_output")
	if toolOutput == nil {
		toolOutput = map[string]any{}
	}

	decision := HandleNormalizedEvent(NormalizedEvent{
		Harness:        "codex",
		ToolResponse:   payload["tool_response"],
		ToolUseID:      getString(payload, "tool_use_id"),
		Event:          normEvent,
		SessionID:      sessionID,
		Cwd:            cwd,
		TranscriptPath: transcriptPath,
		PromptText:     promptText,
		ToolName:       toolName,
		ToolInput:      toolInput,
		ToolOutput:     toolOutput,
		SessionSource:  getString(payload, "source"),
	})

	if normEvent == "session_start" && decision.Action == "warn_once" && decision.SystemNotice != "" {
		b, _ := marshalJSONCompact(map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":     "SessionStart",
				"additionalContext": decision.SystemNotice,
			},
		})
		_, _ = stdout.Write(append(b, '\n'))
		return 0
	}

	if normEvent == "pre_tool" && decision.Action == "deny" {
		b, _ := marshalJSONCompact(map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":            "PreToolUse",
				"permissionDecision":       "deny",
				"permissionDecisionReason": decision.Reason,
			},
		})
		_, _ = stdout.Write(append(b, '\n'))
		return 0
	}

	if normEvent == "post_tool" && decision.Action == "warn_once" && decision.SystemNotice != "" {
		b, _ := marshalJSONCompact(map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":     "PostToolUse",
				"additionalContext": decision.SystemNotice,
			},
		})
		_, _ = stdout.Write(append(b, '\n'))
		return 0
	}

	if normEvent == "user_prompt" {
		if decision.Action == "deny" {
			_, _ = fmt.Fprintln(stderr, decision.Reason)
			return 2
		}
		if decision.Action == "warn_once" && decision.SystemNotice != "" {
			b, _ := marshalJSONCompact(map[string]any{
				"hookSpecificOutput": map[string]any{
					"hookEventName":     "UserPromptSubmit",
					"additionalContext": decision.SystemNotice,
				},
			})
			_, _ = stdout.Write(append(b, '\n'))
			return 0
		}
	}

	return 0
}

func formatStatuslineBadge(harness, sessionID string) string {
	if sessionID == "" {
		return ""
	}
	sess := LoadSession(harness, sessionID)
	if sess == nil {
		return ""
	}
	state := getString(sess, "state")
	if state == "" {
		state = "ACTIVE"
	}
	mins := int(getFloat(sess, "active_seconds") / 60.0)
	cmp := sessionCompactionCount(sess)
	cmpTag := ""
	if cmp > 0 {
		cmpTag = fmt.Sprintf(",c%d", cmp)
	}
	switch state {
	case "LOCKED":
		return fmt.Sprintf("LOCK(%dm%s)", mins, cmpTag)
	case "HANDOFF_READY":
		return fmt.Sprintf("HANDOFF(%dm%s)", mins, cmpTag)
	case "DRAINING":
		return fmt.Sprintf("DRAIN(%dm%s)", mins, cmpTag)
	case "WARNED":
		return fmt.Sprintf("WARN(%dm%s)", mins, cmpTag)
	default:
		if cmp > 0 {
			return fmt.Sprintf("%dm(c%d)", mins, cmp)
		}
		if mins > 0 || harness == "codex" {
			return fmt.Sprintf("%dm", mins)
		}
		return ""
	}
}
