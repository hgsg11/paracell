package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
	"gopkg.in/yaml.v3"
)

const (
	FileName                  = "paracell-factory.yaml"
	ProviderGitHub            = "github"
	DefaultStatusField        = "Status"
	DefaultPlanningColumn     = "計画中"
	DefaultReadyColumn        = "実装待ち"
	DefaultQueuedColumn       = "キュー済み"
	DefaultImplementingColumn = "実装中"
	DefaultInReviewColumn     = "PRレビュー中"
	DefaultDoneColumn         = "Done"
	DefaultNotPlannedColumn   = "実装対象外"
	DefaultFailureLabel       = "要対応"
	DefaultMaxImplementing    = 3
	DefaultReviewPollInterval = 3 * time.Minute
	FailurePollInterval       = 5 * time.Minute
)

type Config struct {
	Tickets   Tickets
	Dispatch  Dispatch
	Implement Implement
}

type Tickets struct {
	Repository   string
	Project      Project
	StatusField  string
	Columns      ticket.BoardColumns
	FailureLabel string
}

type Project struct {
	Owner  string
	Number int
}

type Dispatch struct {
	MaxImplementing int
}

type Implement struct {
	Model              string
	ReviewPollInterval time.Duration
}

type file struct {
	Tickets struct {
		Provider   string `yaml:"provider"`
		Repository string `yaml:"repository"`
		Project    struct {
			Owner  string `yaml:"owner"`
			Number int    `yaml:"number"`
		} `yaml:"project"`
		Status struct {
			Field        string `yaml:"field"`
			Planning     string `yaml:"planning"`
			Ready        string `yaml:"ready"`
			Queued       string `yaml:"queued"`
			Implementing string `yaml:"implementing"`
			InReview     string `yaml:"inReview"`
			Done         string `yaml:"done"`
			NotPlanned   string `yaml:"notPlanned"`
		} `yaml:"status"`
		FailureLabel string `yaml:"failureLabel"`
	} `yaml:"tickets"`
	Dispatch struct {
		MaxImplementing *int `yaml:"maxImplementing"`
	} `yaml:"dispatch"`
	Implement struct {
		Model              string `yaml:"model"`
		ReviewPollInterval string `yaml:"reviewPollInterval"`
	} `yaml:"implement"`
}

func Load(path string) (Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read factory config: %w", err)
	}
	var raw file
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("parse factory config %s: %w", path, err)
	}
	cfg, err := newConfig(raw)
	if err != nil {
		return Config{}, fmt.Errorf("factory config %s: %w", path, err)
	}
	return cfg, nil
}

func newConfig(raw file) (Config, error) {
	tickets, err := newTickets(raw)
	if err != nil {
		return Config{}, err
	}
	maxImplementing := DefaultMaxImplementing
	if raw.Dispatch.MaxImplementing != nil {
		maxImplementing = *raw.Dispatch.MaxImplementing
	}
	if _, err := ticket.NewImplementingSlots(maxImplementing, 0); err != nil {
		return Config{}, fmt.Errorf("dispatch.maxImplementing: %w", err)
	}
	pollInterval := DefaultReviewPollInterval
	if raw.Implement.ReviewPollInterval != "" {
		pollInterval, err = time.ParseDuration(raw.Implement.ReviewPollInterval)
		if err != nil {
			return Config{}, fmt.Errorf("implement.reviewPollInterval: %w", err)
		}
		if pollInterval <= 0 {
			return Config{}, fmt.Errorf("implement.reviewPollInterval must be positive, got %s", pollInterval)
		}
	}
	return Config{
		Tickets:   tickets,
		Dispatch:  Dispatch{MaxImplementing: maxImplementing},
		Implement: Implement{Model: strings.TrimSpace(raw.Implement.Model), ReviewPollInterval: pollInterval},
	}, nil
}

func newTickets(raw file) (Tickets, error) {
	if raw.Tickets.Provider != ProviderGitHub {
		return Tickets{}, fmt.Errorf("tickets.provider must be %q, got %q", ProviderGitHub, raw.Tickets.Provider)
	}
	repository := strings.TrimSpace(raw.Tickets.Repository)
	if repository == "" {
		return Tickets{}, errors.New("tickets.repository is required")
	}
	owner := strings.TrimSpace(raw.Tickets.Project.Owner)
	if owner == "" {
		return Tickets{}, errors.New("tickets.project.owner is required")
	}
	if raw.Tickets.Project.Number < 1 {
		return Tickets{}, fmt.Errorf("tickets.project.number must be at least 1, got %d", raw.Tickets.Project.Number)
	}
	status := raw.Tickets.Status
	columns, err := ticket.NewBoardColumns(
		withDefault(status.Planning, DefaultPlanningColumn),
		withDefault(status.Ready, DefaultReadyColumn),
		withDefault(status.Queued, DefaultQueuedColumn),
		withDefault(status.Implementing, DefaultImplementingColumn),
		withDefault(status.InReview, DefaultInReviewColumn),
		withDefault(status.Done, DefaultDoneColumn),
		withDefault(status.NotPlanned, DefaultNotPlannedColumn),
	)
	if err != nil {
		return Tickets{}, fmt.Errorf("tickets.status: %w", err)
	}
	return Tickets{
		Repository:   repository,
		Project:      Project{Owner: owner, Number: raw.Tickets.Project.Number},
		StatusField:  withDefault(status.Field, DefaultStatusField),
		Columns:      columns,
		FailureLabel: withDefault(raw.Tickets.FailureLabel, DefaultFailureLabel),
	}, nil
}

func withDefault(value string, fallback string) string {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		return trimmed
	}
	return fallback
}
