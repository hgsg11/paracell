package factory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	factoryworkflow "github.com/hgsg11/paracell/internal/factory/workflow"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/operatorservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"google.golang.org/grpc"
)

type stubOperator struct {
	operatorservice.OperatorServiceClient
	custom  map[string]enumspb.IndexedValueType
	listErr error
	addErr  error
	added   []*operatorservice.AddSearchAttributesRequest
}

func (s *stubOperator) ListSearchAttributes(context.Context, *operatorservice.ListSearchAttributesRequest, ...grpc.CallOption) (*operatorservice.ListSearchAttributesResponse, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return &operatorservice.ListSearchAttributesResponse{CustomAttributes: s.custom}, nil
}

func (s *stubOperator) AddSearchAttributes(_ context.Context, request *operatorservice.AddSearchAttributesRequest, _ ...grpc.CallOption) (*operatorservice.AddSearchAttributesResponse, error) {
	s.added = append(s.added, request)
	if s.addErr != nil {
		return nil, s.addErr
	}
	return &operatorservice.AddSearchAttributesResponse{}, nil
}

type stubSchedules struct {
	client.ScheduleClient
	err     error
	created []string
}

func (s *stubSchedules) Create(_ context.Context, options client.ScheduleOptions) (client.ScheduleHandle, error) {
	s.created = append(s.created, options.ID)
	return nil, s.err
}

func TestEnsureTicketStatusAttribute_AC3_なければKeywordとして追加する(t *testing.T) {
	operator := &stubOperator{}

	err := ensureTicketStatusAttribute(context.Background(), operator, "ns")

	if err != nil {
		t.Fatal(err)
	}
	if len(operator.added) != 1 || operator.added[0].Namespace != "ns" ||
		operator.added[0].SearchAttributes[factoryworkflow.TicketStatusAttribute] != enumspb.INDEXED_VALUE_TYPE_KEYWORD {
		t.Fatalf("added = %+v, want TicketStatus as a keyword in ns", operator.added)
	}
}

func TestEnsureTicketStatusAttribute_AC3_operatorのエラーをnamespaceと共に返す(t *testing.T) {
	unavailable := errors.New("operator unavailable")
	cases := []struct {
		name      string
		operator  *stubOperator
		wantAdded int
	}{
		{"一覧の失敗", &stubOperator{listErr: unavailable}, 0},
		{"追加の失敗", &stubOperator{addErr: unavailable}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ensureTicketStatusAttribute(context.Background(), tc.operator, "ns")

			if !errors.Is(err, unavailable) || !strings.Contains(err.Error(), "ns") {
				t.Fatalf("error = %v, want the operator error with namespace ns", err)
			}
			if len(tc.operator.added) != tc.wantAdded {
				t.Fatalf("added = %d requests, want %d", len(tc.operator.added), tc.wantAdded)
			}
		})
	}
}

func TestEnsureTicketStatusAttribute_AC3_あれば追加しない(t *testing.T) {
	operator := &stubOperator{custom: map[string]enumspb.IndexedValueType{factoryworkflow.TicketStatusAttribute: enumspb.INDEXED_VALUE_TYPE_KEYWORD}}

	err := ensureTicketStatusAttribute(context.Background(), operator, "ns")

	if err != nil || len(operator.added) != 0 {
		t.Fatalf("err = %v, added = %+v; want nothing added", err, operator.added)
	}
}

func TestScheduleOptions_AC3_enqueueは5分ごとdispatchは1時間ごとに前の回が動いていれば飛ばす(t *testing.T) {
	got := scheduleOptions("q")

	want := []struct {
		id         string
		every      time.Duration
		workflowID string
		workflow   string
	}{
		{EnqueueScheduleID, 5 * time.Minute, factoryworkflow.EnqueueWorkflowID, factoryworkflow.EnqueueWorkflowName},
		{DispatchScheduleID, time.Hour, factoryworkflow.DispatchTickWorkflowID, factoryworkflow.DispatchTickWorkflowName},
	}
	if len(got) != len(want) {
		t.Fatalf("schedules = %+v", got)
	}
	for i, w := range want {
		options := got[i]
		action, ok := options.Action.(*client.ScheduleWorkflowAction)
		if !ok || options.ID != w.id || len(options.Spec.Intervals) != 1 || options.Spec.Intervals[0].Every != w.every ||
			options.Overlap != enumspb.SCHEDULE_OVERLAP_POLICY_SKIP || action.ID != w.workflowID || action.Workflow != w.workflow || action.TaskQueue != "q" {
			t.Errorf("schedule %d = %+v, action = %+v; want %+v", i, options, options.Action, w)
		}
	}
}

func TestEnsureSchedules_AC3_既にあるScheduleは成功として扱う(t *testing.T) {
	schedules := &stubSchedules{err: temporal.ErrScheduleAlreadyRunning}

	err := ensureSchedules(context.Background(), schedules, "q")

	if err != nil || !slices.Equal(schedules.created, []string{EnqueueScheduleID, DispatchScheduleID}) {
		t.Fatalf("err = %v, created = %v; want both schedules tried without an error", err, schedules.created)
	}
}

func TestEnsureSchedules_AC3_ほかのエラーはScheduleIDを添えて返す(t *testing.T) {
	failure := errors.New("permission denied")
	schedules := &stubSchedules{err: failure}

	err := ensureSchedules(context.Background(), schedules, "q")

	if !errors.Is(err, failure) || len(schedules.created) != 1 {
		t.Fatalf("err = %v, created = %v; want the error after the first schedule", err, schedules.created)
	}
}
