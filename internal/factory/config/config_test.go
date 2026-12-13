package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
)

const minimalTickets = "tickets:\n  provider: github\n  repository: hgsg11/paracell\n  project:\n    owner: hgsg11\n    number: 1\n"

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func columnsOf(t *testing.T, columns ticket.BoardColumns) []string {
	t.Helper()
	names := []string{columns.Ready()}
	for _, status := range []ticket.TicketStatus{ticket.StatusQueued, ticket.StatusImplementing, ticket.StatusInReview, ticket.StatusDone} {
		column, err := columns.ColumnOf(status)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, column)
	}
	return append(names, columns.NotPlanned())
}

func TestLoad_AC6_すべての項目を読む(t *testing.T) {
	path := writeConfig(t, `tickets:
  provider: github
  repository: hgsg11/paracell
  project:
    owner: hgsg11
    number: 1
  status:
    field: Stage
    planning: Planning
    ready: Ready
    queued: Queued
    implementing: Implementing
    inReview: In review
    done: Shipped
    notPlanned: Won't do
  failureLabel: needs-human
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
	if cfg.Tickets.Repository != "hgsg11/paracell" || cfg.Tickets.Project != (Project{Owner: "hgsg11", Number: 1}) || cfg.Tickets.StatusField != "Stage" || cfg.Tickets.FailureLabel != "needs-human" {
		t.Fatalf("tickets = %+v", cfg.Tickets)
	}
	if got, want := strings.Join(columnsOf(t, cfg.Tickets.Columns), ","), "Ready,Queued,Implementing,In review,Shipped,Won't do"; got != want {
		t.Fatalf("columns = %s, want %s", got, want)
	}
	if !cfg.Tickets.Columns.IsWithdrawal("Planning") {
		t.Fatal("the planning column is not Planning")
	}
	if cfg.Dispatch.MaxImplementing != 5 || cfg.Implement.Model != "opus" || cfg.Implement.ReviewPollInterval != 90*time.Second {
		t.Fatalf("dispatch = %+v, implement = %+v", cfg.Dispatch, cfg.Implement)
	}
}

func TestLoad_AC6_省略した項目は既定値になる(t *testing.T) {
	path := writeConfig(t, minimalTickets)

	cfg, err := Load(path)

	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tickets.FailureLabel != "要対応" || cfg.Tickets.StatusField != "Status" {
		t.Fatalf("failureLabel = %q, status field = %q; want 要対応 and Status", cfg.Tickets.FailureLabel, cfg.Tickets.StatusField)
	}
	if got, want := strings.Join(columnsOf(t, cfg.Tickets.Columns), ","), "実装待ち,キュー済み,実装中,PRレビュー中,Done,実装対象外"; got != want {
		t.Fatalf("columns = %s, want %s", got, want)
	}
	if !cfg.Tickets.Columns.IsWithdrawal("計画中") {
		t.Fatal("the planning column is not 計画中")
	}
	if cfg.Dispatch.MaxImplementing != 3 || cfg.Implement.ReviewPollInterval != 3*time.Minute {
		t.Fatalf("defaults = %+v, %+v; want maxImplementing 3 and reviewPollInterval 3m", cfg.Dispatch, cfg.Implement)
	}
	if cfg.Implement.Model != "" {
		t.Fatalf("model = %q, want empty", cfg.Implement.Model)
	}
}

func TestLoad_AC6_空白だけの失敗ラベルは既定値になる(t *testing.T) {
	path := writeConfig(t, minimalTickets+"  failureLabel: \"  \"\n")

	cfg, err := Load(path)

	if err != nil || cfg.Tickets.FailureLabel != "要対応" {
		t.Fatalf("failureLabel = %q, %v; want 要対応", cfg.Tickets.FailureLabel, err)
	}
}

func TestLoad_AC6_不正な設定を拒否する(t *testing.T) {
	project := "  project:\n    owner: hgsg11\n    number: 1\n"
	cases := map[string]struct {
		content string
		message string
	}{
		"repositoryがない":     {"tickets:\n  provider: github\n" + project, "tickets.repository is required"},
		"repositoryが空白だけ":   {"tickets:\n  provider: github\n  repository: \"  \"\n" + project, "tickets.repository is required"},
		"providerがgithub以外": {"tickets:\n  provider: gitlab\n  repository: a/b\n" + project, "tickets.provider"},
		"providerがない":       {"tickets:\n  repository: a/b\n" + project, "tickets.provider"},
		"projectがない":        {"tickets:\n  provider: github\n  repository: a/b\n", "tickets.project.owner"},
		"projectの番号がない":     {"tickets:\n  provider: github\n  repository: a/b\n  project:\n    owner: hgsg11\n", "tickets.project.number"},
		"Statusの値が重なる":      {minimalTickets + "  status:\n    queued: 実装中\n", "tickets.status"},
		"選択条件は持たない":         {minimalTickets + "  select:\n    labels: [ready]\n", "select"},
		"failedLabelは持たない":  {minimalTickets + "  failedLabel: factory-failed\n", "failedLabel"},
		"maxImplementingが0": {minimalTickets + "dispatch:\n  maxImplementing: 0\n", "dispatch.maxImplementing"},
		"maxImplementingが負": {minimalTickets + "dispatch:\n  maxImplementing: -1\n", "dispatch.maxImplementing"},
		"pollIntervalが読めない": {minimalTickets + "implement:\n  reviewPollInterval: soon\n", "implement.reviewPollInterval"},
		"pollIntervalが0":    {minimalTickets + "implement:\n  reviewPollInterval: 0s\n", "implement.reviewPollInterval"},
		"pollIntervalが負":    {minimalTickets + "implement:\n  reviewPollInterval: -1m\n", "implement.reviewPollInterval"},
		"templateは持たない":     {minimalTickets + "template: self\n", "template"},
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
