package review

import "time"

type EventKind string

const (
	EventReview  EventKind = "review"
	EventComment EventKind = "comment"
)

type Verdict string

const (
	VerdictApproved         Verdict = "approved"
	VerdictChangesRequested Verdict = "changes_requested"
	VerdictCommented        Verdict = "commented"
)

type Event struct {
	Kind    EventKind
	Verdict Verdict
	At      time.Time
}

func (r Review) UnhandledEvents(events []Event) []Event {
	var unhandled []Event
	for _, event := range events {
		if event.At.After(r.HandledUntil) {
			unhandled = append(unhandled, event)
		}
	}
	return unhandled
}

func (r *Review) AcknowledgeEvents(events []Event) error {
	latest := r.HandledUntil
	for _, event := range events {
		if event.At.After(latest) {
			latest = event.At
		}
	}
	return r.Acknowledge(latest)
}
