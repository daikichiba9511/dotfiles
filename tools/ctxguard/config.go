package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type ThresholdsConfig struct {
	Enforcement               string  `json:"enforcement"` // "warn" (default: auto-handoff + notice only) | "lock" (hard deny/terminate)
	WarnCtxPct                float64 `json:"warn_ctx_pct"`
	LockCtxPct                float64 `json:"lock_ctx_pct"`
	HardLockCtxPct            float64 `json:"hard_lock_ctx_pct"`
	WarnCtxTokens             int     `json:"warn_ctx_tokens"`
	LockCtxTokens             int     `json:"lock_ctx_tokens"`
	HardLockCtxTokens         int     `json:"hard_lock_ctx_tokens"`
	WarnActiveMinutes         float64 `json:"warn_active_minutes"`
	LockActiveMinutes         float64 `json:"lock_active_minutes"`
	WarnToolCalls             int     `json:"warn_tool_calls"`
	LockToolCalls             int     `json:"lock_tool_calls"`
	DrainMaxToolCalls         int     `json:"drain_max_tool_calls"`
	DrainMaxActiveMinutes     float64 `json:"drain_max_active_minutes"`
	ActiveGapCapSeconds       float64 `json:"active_gap_cap_seconds"`
	ExtendActiveMinutes       float64 `json:"extend_active_minutes"`
	ExtendToolCalls           int     `json:"extend_tool_calls"`
	LockOnCompaction          bool    `json:"lock_on_compaction"`
	MaxCompactions            int     `json:"max_compactions"`
	CompactionDebounceSeconds float64 `json:"compaction_debounce_seconds"`
}

type HandoffConfig struct {
	AutoResumeOnSessionStart bool    `json:"auto_resume_on_session_start"`
	AutoResumeTTLMinutes     float64 `json:"auto_resume_ttl_minutes"`
	AutoResumeMaxChars       int     `json:"auto_resume_max_chars"`
}

type HistoryBlockConfig struct {
	Enabled                 bool     `json:"enabled"`
	ExplicitSkillTTLSeconds float64  `json:"explicit_skill_ttl_seconds"`
	ExplicitSkills          []string `json:"explicit_skills"`
}

type ExternalJobsConfig struct {
	PueueEnabled                 bool    `json:"pueue_enabled"`
	PueueTimeoutSeconds          float64 `json:"pueue_timeout_seconds"`
	PueueMaxTasks                int     `json:"pueue_max_tasks"`
	PueueIncludeScheduledStashed bool    `json:"pueue_include_scheduled_stashed"`
}

type AuditorTarget struct {
	Harness string `json:"harness"`
	Model   string `json:"model"`
}

type AuditorConfig struct {
	TimeoutSeconds            int                      `json:"timeout_seconds"`
	MaxPacketChars            int                      `json:"max_packet_chars"`
	DefaultTestTimeoutSeconds int                      `json:"default_test_timeout_seconds"`
	CrossVendor               map[string]AuditorTarget `json:"cross_vendor"`
	Fallback                  AuditorTarget            `json:"fallback"`
}

type Config struct {
	Thresholds   ThresholdsConfig   `json:"thresholds"`
	Handoff      HandoffConfig      `json:"handoff"`
	HistoryBlock HistoryBlockConfig `json:"history_block"`
	ExternalJobs ExternalJobsConfig `json:"external_jobs"`
	Auditor      AuditorConfig      `json:"auditor"`
}

func DefaultConfig() Config {
	return Config{
		Thresholds: ThresholdsConfig{
			Enforcement:               "warn",
			WarnCtxPct:                60,
			LockCtxPct:                75,
			HardLockCtxPct:            85,
			WarnCtxTokens:             240000,
			LockCtxTokens:             320000,
			HardLockCtxTokens:         380000,
			WarnActiveMinutes:         150,
			LockActiveMinutes:         210,
			WarnToolCalls:             300,
			LockToolCalls:             400,
			DrainMaxToolCalls:         30,
			DrainMaxActiveMinutes:     15,
			ActiveGapCapSeconds:       300,
			ExtendActiveMinutes:       30,
			ExtendToolCalls:           60,
			LockOnCompaction:          true,
			MaxCompactions:            2,
			CompactionDebounceSeconds: 120,
		},
		Handoff: HandoffConfig{
			AutoResumeOnSessionStart: true,
			AutoResumeTTLMinutes:     30,
			AutoResumeMaxChars:       8000,
		},
		HistoryBlock: HistoryBlockConfig{
			Enabled:                 true,
			ExplicitSkillTTLSeconds: 1200,
			ExplicitSkills:          []string{"reflect", "automate-me"},
		},
		ExternalJobs: ExternalJobsConfig{
			PueueEnabled:                 true,
			PueueTimeoutSeconds:          3,
			PueueMaxTasks:                20,
			PueueIncludeScheduledStashed: true,
		},
		Auditor: AuditorConfig{
			TimeoutSeconds:            90,
			MaxPacketChars:            120000,
			DefaultTestTimeoutSeconds: 30,
			CrossVendor: map[string]AuditorTarget{
				"claude": {Harness: "codex", Model: "gpt-6.2-astra"},
				"codex":  {Harness: "agy", Model: "gemini-4-carbon-high"},
				"agy":    {Harness: "codex", Model: "gpt-6.2-astra"},
			},
			Fallback: AuditorTarget{Harness: "claude", Model: "sonnet"},
		},
	}
}

func expandUser(p string) string {
	if p == "" {
		return p
	}
	if p == "~" {
		if h, err := os.UserHomeDir(); err == nil {
			return h
		}
		return p
	}
	if len(p) >= 2 && p[0] == '~' && (p[1] == '/' || p[1] == filepath.Separator) {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

func GetConfigPath() string {
	if override := os.Getenv("CTXGUARD_CONFIG"); override != "" {
		return expandUser(override)
	}
	base := expandUser(os.Getenv("XDG_CONFIG_HOME"))
	if base == "" {
		h, _ := os.UserHomeDir()
		base = filepath.Join(h, ".config")
	}
	return filepath.Join(base, "ctxguard", "config.json")
}

func GetStateDir() string {
	if override := os.Getenv("CTXGUARD_STATE_DIR"); override != "" {
		return expandUser(override)
	}
	base := expandUser(os.Getenv("XDG_STATE_HOME"))
	if base == "" {
		h, _ := os.UserHomeDir()
		base = filepath.Join(h, ".local", "state")
	}
	return filepath.Join(base, "ctxguard")
}

func LoadConfig() Config {
	cfg := DefaultConfig()
	data, err := os.ReadFile(GetConfigPath())
	if err != nil {
		return cfg
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	if cfg.Thresholds.Enforcement != "lock" && cfg.Thresholds.Enforcement != "warn" {
		cfg.Thresholds.Enforcement = "warn"
	}
	return cfg
}
