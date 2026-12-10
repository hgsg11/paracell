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
	DefaultMaxImplementing    = 3
	DefaultReviewPollInterval = 3 * time.Minute
	createdSinceLayout        = "2006-01-02"
)

type Config struct {
	Tickets   Tickets
	Dispatch  Dispatch
	Implement Implement
}

type Tickets struct {
	Repository  string
	Select      Selection
	FailedLabel string
}

type Selection struct {
	Authors      []string
	CreatedSince string
	Labels       []string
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
		Select     struct {
			Authors      []string `yaml:"authors"`
			CreatedSince string   `yaml:"createdSince"`
			Labels       []string `yaml:"labels"`
		} `yaml:"select"`
		FailedLabel string `yaml:"failedLabel"`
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
	failedLabel := strings.TrimSpace(raw.Tickets.FailedLabel)
	if failedLabel == "" {
		return Tickets{}, errors.New("tickets.failedLabel is required")
	}
	createdSince := strings.TrimSpace(raw.Tickets.Select.CreatedSince)
	if createdSince != "" {
		if _, err := time.Parse(createdSinceLayout, createdSince); err != nil {
			return Tickets{}, fmt.Errorf("tickets.select.createdSince must be a date like 2026-01-31: %w", err)
		}
	}
	return Tickets{
		Repository: repository,
		Select: Selection{
			Authors:      raw.Tickets.Select.Authors,
			CreatedSince: createdSince,
			Labels:       raw.Tickets.Select.Labels,
		},
		FailedLabel: failedLabel,
	}, nil
}
