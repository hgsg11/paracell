package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad_AC6_すべての項目を読む(t *testing.T) {
	path := writeConfig(t, `tickets:
  provider: github
  repository: hgsg11/paracell
  select:
    authors: [hgsg11, bot]
    createdSince: "2026-12-01"
    labels: [ready]
  failedLabel: factory-failed
dispatch:
  maxImplementing: 5
implement:
  model: opus
  reviewPollInterval: 90s
`)

	cfg, err := Load(path)

	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tickets.Repository != "hgsg11/paracell" || cfg.Tickets.FailedLabel != "factory-failed" {
		t.Fatalf("tickets = %+v", cfg.Tickets)
	}
	if !slices.Equal(cfg.Tickets.Select.Authors, []string{"hgsg11", "bot"}) || cfg.Tickets.Select.CreatedSince != "2026-12-01" || !slices.Equal(cfg.Tickets.Select.Labels, []string{"ready"}) {
		t.Fatalf("select = %+v", cfg.Tickets.Select)
	}
	if cfg.Dispatch.MaxImplementing != 5 || cfg.Implement.Model != "opus" || cfg.Implement.ReviewPollInterval != 90*time.Second {
		t.Fatalf("dispatch = %+v, implement = %+v", cfg.Dispatch, cfg.Implement)
	}
}

func TestLoad_AC6_省略した項目は既定値になる(t *testing.T) {
	path := writeConfig(t, "tickets:\n  provider: github\n  repository: hgsg11/paracell\n  failedLabel: factory-failed\n")

	cfg, err := Load(path)

	if err != nil {
		t.Fatal(err)
	}
	if cfg.Dispatch.MaxImplementing != 3 || cfg.Implement.ReviewPollInterval != 3*time.Minute {
		t.Fatalf("defaults = %+v, %+v; want maxImplementing 3 and reviewPollInterval 3m", cfg.Dispatch, cfg.Implement)
	}
	if cfg.Implement.Model != "" || len(cfg.Tickets.Select.Authors) != 0 {
		t.Fatalf("optional values = %+v, %+v", cfg.Implement, cfg.Tickets)
	}
}

func TestLoad_AC6_不正な設定を拒否する(t *testing.T) {
	valid := "tickets:\n  provider: github\n  repository: a/b\n  failedLabel: factory-failed\n"
	cases := map[string]struct {
		content string
		message string
	}{
		"repositoryがない":      {"tickets:\n  provider: github\n  failedLabel: factory-failed\n", "tickets.repository is required"},
		"repositoryが空白だけ":    {"tickets:\n  provider: github\n  repository: \"  \"\n  failedLabel: factory-failed\n", "tickets.repository is required"},
		"failedLabelがない":     {"tickets:\n  provider: github\n  repository: a/b\n", "tickets.failedLabel is required"},
		"failedLabelが空白だけ":   {"tickets:\n  provider: github\n  repository: a/b\n  failedLabel: \"  \"\n", "tickets.failedLabel is required"},
		"providerがgithub以外":  {"tickets:\n  provider: gitlab\n  repository: a/b\n  failedLabel: factory-failed\n", "tickets.provider"},
		"providerがない":        {"tickets:\n  repository: a/b\n  failedLabel: factory-failed\n", "tickets.provider"},
		"maxImplementingが0":  {valid + "dispatch:\n  maxImplementing: 0\n", "dispatch.maxImplementing"},
		"maxImplementingが負":  {valid + "dispatch:\n  maxImplementing: -1\n", "dispatch.maxImplementing"},
		"pollIntervalが読めない":  {valid + "implement:\n  reviewPollInterval: soon\n", "implement.reviewPollInterval"},
		"pollIntervalが0":     {valid + "implement:\n  reviewPollInterval: 0s\n", "implement.reviewPollInterval"},
		"pollIntervalが負":     {valid + "implement:\n  reviewPollInterval: -1m\n", "implement.reviewPollInterval"},
		"createdSinceが日付でない": {valid + "  select:\n    createdSince: yesterday\n", "tickets.select.createdSince"},
		"templateは持たない":      {valid + "template: self\n", "template"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeConfig(t, tc.content)

			_, err := Load(path)

			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("Load error = %v, want it to mention %q", err, tc.message)
			}
		})
	}
}

func TestLoad_AC6_ファイルがなければエラーにする(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), FileName))

	if err == nil || !strings.Contains(err.Error(), "read factory config") {
		t.Fatalf("Load error = %v", err)
	}
}
