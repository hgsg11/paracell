package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/hgsg11/paracell/internal/engine/domain"
	"github.com/hgsg11/paracell/internal/engine/domain/plan"
	"github.com/hgsg11/paracell/internal/engine/query"
	"github.com/hgsg11/paracell/internal/engine/usecase"
	"github.com/hgsg11/paracell/internal/factory/domain/ticket"
)

type stubTicketViews struct {
	views []query.TicketView
	err   error
}

func (s stubTicketViews) ListTicketViews(context.Context) ([]query.TicketView, error) {
	return s.views, s.err
}

type stubStarter struct {
	output usecase.StartTicketOutput
	err    error
	inputs []usecase.StartTicketInput
}

func (s *stubStarter) Execute(_ context.Context, input usecase.StartTicketInput) (usecase.StartTicketOutput, error) {
	s.inputs = append(s.inputs, input)
	return s.output, s.err
}

type stubFinisher struct {
	err    error
	issues []string
}

func (s *stubFinisher) Execute(_ context.Context, input usecase.DoneTicketInput) error {
	s.issues = append(s.issues, input.Issue)
	return s.err
}

type stubAbandoner struct {
	err    error
	issues []string
}

func (s *stubAbandoner) Execute(_ context.Context, input usecase.AbandonTicketInput) error {
	s.issues = append(s.issues, input.Issue)
	return s.err
}

type stubDequeuer struct {
	err    error
	issues []string
}

func (s *stubDequeuer) Execute(_ context.Context, input usecase.DequeueCellInput) error {
	s.issues = append(s.issues, input.Issue)
	return s.err
}

func TestEngineBridge_AC4_QueuedTicketsはチケットのあるViewだけを開始済みかどうかと共に返す(t *testing.T) {
	bridge := EngineBridge{Tickets: stubTicketViews{views: []query.TicketView{
		{Issue: "1", Cell: &query.CellView{Name: "1"}},
		{Issue: "2", BlockedBy: []string{"1"}},
		{Cell: &query.CellView{Name: "loose"}},
	}}}

	got, err := bridge.QueuedTickets(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if want := (ticket.RegisteredTickets{{Issue: "1", Started: true}, {Issue: "2"}}); !slices.Equal(got, want) {
		t.Fatalf("QueuedTickets = %+v, want %+v", got, want)
	}
}

func TestEngineBridge_AC4_StartTicketはengineの結果をStartResultに詰め替える(t *testing.T) {
	cases := map[string]struct {
		output usecase.StartTicketOutput
		err    error
		want   ticket.StartResult
	}{
		"開始した": {output: usecase.StartTicketOutput{Started: true}, want: ticket.StartResultStarted},
		"開始済み": {output: usecase.StartTicketOutput{}, want: ticket.StartResultAlreadyStarted},
		"待ち":   {err: fmt.Errorf("issue 2 cannot start yet: it waits for issues 1: %w", plan.ErrBlocked), want: ticket.StartResultWaiting},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			starter := &stubStarter{output: tc.output, err: tc.err}
			bridge := EngineBridge{Start: starter}

			got, err := bridge.StartTicket(context.Background(), "2")

			if err != nil || got != tc.want {
				t.Fatalf("StartTicket = %q, %v; want %q", got, err, tc.want)
			}
			if want := []usecase.StartTicketInput{{Issue: "2", Headless: true}}; !slices.Equal(starter.inputs, want) {
				t.Fatalf("inputs = %+v, want a headless start", starter.inputs)
			}
		})
	}
}

func TestEngineBridge_AC4_StartTicketは待ち以外のエラーをそのまま返す(t *testing.T) {
	failure := fmt.Errorf("issue 2 is not queued: %w", domain.ErrNotFound)
	bridge := EngineBridge{Start: &stubStarter{err: failure}}

	_, err := bridge.StartTicket(context.Background(), "2")

	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("error = %v, want the engine error", err)
	}
}

func TestEngineBridge_AC4_TicketWorkdirは開始済みチケットのCellディレクトリを返す(t *testing.T) {
	bridge := EngineBridge{Root: "/project", Tickets: stubTicketViews{views: []query.TicketView{
		{Issue: "1"},
		{Issue: "2", Cell: &query.CellView{Name: "cell-2", Directory: filepath.Join("cells", "named-by-engine")}},
	}}}

	got, err := bridge.TicketWorkdir(context.Background(), "2")

	if err != nil || got != filepath.Join("/project", "cells", "named-by-engine") {
		t.Fatalf("TicketWorkdir = %q, %v", got, err)
	}
	if _, err := bridge.TicketWorkdir(context.Background(), "1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("TicketWorkdir of a waiting ticket = %v, want ErrNotFound", err)
	}
}

func TestEngineBridge_AC4_AbandonTicketは依存による拒否をAbandonResultに詰め替える(t *testing.T) {
	rejected := fmt.Errorf("issue 1 cannot be withdrawn: issues 2 modify the files it creates: %w", plan.ErrHasDependents)
	bridge := EngineBridge{Abandon: &stubAbandoner{err: rejected}}

	got, err := bridge.AbandonTicket(context.Background(), "1")

	if err != nil || !got.IsRejected() || got.RejectedReason != rejected.Error() {
		t.Fatalf("AbandonTicket = %+v, %v; want a rejection with the engine message", got, err)
	}
}

func TestEngineBridge_AC4_AbandonTicketは成功とほかのエラーを区別する(t *testing.T) {
	abandoner := &stubAbandoner{}
	bridge := EngineBridge{Abandon: abandoner}

	got, err := bridge.AbandonTicket(context.Background(), "1")

	if err != nil || got.IsRejected() || !slices.Equal(abandoner.issues, []string{"1"}) {
		t.Fatalf("AbandonTicket = %+v, %v, calls %v", got, err, abandoner.issues)
	}
	failure := errors.New("state is locked")
	if _, err := (EngineBridge{Abandon: &stubAbandoner{err: failure}}).AbandonTicket(context.Background(), "1"); !errors.Is(err, failure) {
		t.Fatalf("AbandonTicket error = %v, want %v", err, failure)
	}
}

func TestEngineBridge_AC4_FinishTicketとDropTicketはdoneとdequeueをissueで呼ぶ(t *testing.T) {
	finisher := &stubFinisher{}
	dequeuer := &stubDequeuer{}
	bridge := EngineBridge{Finish: finisher, Dequeue: dequeuer}

	if err := bridge.FinishTicket(context.Background(), "3"); err != nil {
		t.Fatal(err)
	}
	if err := bridge.DropTicket(context.Background(), "4"); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(finisher.issues, []string{"3"}) || !slices.Equal(dequeuer.issues, []string{"4"}) {
		t.Fatalf("done = %v, dequeue = %v", finisher.issues, dequeuer.issues)
	}
}

func TestEngineBridge_AC4_NewEngineBridgeはengineのuse_caseをつなぐ(t *testing.T) {
	engine := NewEngine(t.TempDir(), nil)

	bridge := NewEngineBridge("/project", engine)

	if bridge.Root != "/project" {
		t.Fatalf("root = %q", bridge.Root)
	}
	if !reflect.DeepEqual(bridge.Tickets, engine.TicketViews) || !reflect.DeepEqual(bridge.Start, engine.Start) ||
		!reflect.DeepEqual(bridge.Finish, engine.Done) || !reflect.DeepEqual(bridge.Abandon, engine.Abandon) ||
		!reflect.DeepEqual(bridge.Dequeue, engine.Dequeue) {
		t.Fatalf("bridge = %+v, want the engine's use cases", bridge)
	}
}

func TestEngineBridge_AC4_engineのエラーをそのまま返す(t *testing.T) {
	failure := errors.New("state is locked")
	failing := EngineBridge{
		Tickets: stubTicketViews{err: failure},
		Finish:  &stubFinisher{err: failure},
		Dequeue: &stubDequeuer{err: failure},
	}
	calls := map[string]func() error{
		"QueuedTickets": func() error { _, err := failing.QueuedTickets(context.Background()); return err },
		"TicketWorkdir": func() error { _, err := failing.TicketWorkdir(context.Background(), "1"); return err },
		"FinishTicket":  func() error { return failing.FinishTicket(context.Background(), "1") },
		"DropTicket":    func() error { return failing.DropTicket(context.Background(), "1") },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()

			if !errors.Is(err, failure) {
				t.Fatalf("%s error = %v, want %v", name, err, failure)
			}
		})
	}
}
