package view

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hgsg11/paracell/internal/engine/query"
)

func ticketRowLines(model Model) []string {
	return strings.Split(stripANSI(model.View()), "\n")
}

func ticketRowFields(line string) []string {
	_, right, _ := strings.Cut(line, "│")
	return strings.Fields(right)
}

func TestModel_AC1_待機中のチケットだけでもnoCellsではなくチケットの行を出す(t *testing.T) {
	model := NewModel([]query.TicketView{
		{Issue: "901", Title: "テスト一"},
		{Issue: "902", Title: "テスト二", BlockedBy: []string{"901"}},
	}, []string{"self"})

	view := stripANSI(model.View())

	if strings.Contains(view, "no cells") || strings.Contains(view, "no tickets") {
		t.Fatalf("empty list shown: %q", view)
	}
	if !strings.Contains(view, "テスト一") || !strings.Contains(view, "テスト二") {
		t.Fatalf("ticket rows missing: %q", view)
	}
}

func TestModelはチケットがなければnoTicketsを出す(t *testing.T) {
	model := NewModel(nil, []string{"self"})

	view := stripANSI(model.View())

	if !strings.Contains(view, "no tickets") || !strings.HasPrefix(view, "paracell / tickets") {
		t.Fatalf("view = %q", view)
	}
}

func TestModel_AC2_塞ぐPlanのない待機中はreadyで塞がれた待機中はwaitと塞ぐissueを出す(t *testing.T) {
	model := NewModel([]query.TicketView{
		{Issue: "901", Title: "テスト一"},
		{Issue: "902", Title: "テスト二", BlockedBy: []string{"901", "903"}},
	}, []string{"self"})

	lines := ticketRowLines(model)

	if got := ticketRowFields(lines[2]); strings.Join(got, " ") != "テスト一 - ready" {
		t.Fatalf("ready row = %q", lines[2])
	}
	if got := ticketRowFields(lines[3]); strings.Join(got, " ") != "テスト二 - wait 901,903" {
		t.Fatalf("waiting row = %q", lines[3])
	}
}

func TestModel_AC8_開始済みのチケットは進み具合もPR番号も出さずハイフンを出す(t *testing.T) {
	model := NewModel([]query.TicketView{startedTicketRow("123", "self")}, []string{"self"})

	lines := ticketRowLines(model)

	if fields := ticketRowFields(lines[2]); strings.Join(fields, " ") != "123 self -" {
		t.Fatalf("started row = %q", lines[2])
	}
}

func TestModel_AC5_チケットのないCellをCell名とテンプレートとステータスのハイフンで出す(t *testing.T) {
	forked := query.TicketView{Cell: &query.CellView{Name: "fork-500", Label: "stale-label", Template: "self", Status: "ready"}}
	model := NewModel([]query.TicketView{startedTicketRow("123", "self"), forked}, []string{"self"})

	lines := ticketRowLines(model)

	if fields := ticketRowFields(lines[3]); strings.Join(fields, " ") != "fork-500 self -" {
		t.Fatalf("forked row = %q", lines[3])
	}
}

func TestModel_AC6_Cellのない行でenterとdeleteを押すとエラー行を出し何もしない(t *testing.T) {
	waiting := query.TicketView{Issue: "902", Title: "テスト二", BlockedBy: []string{"901"}}
	model := NewModel([]query.TicketView{startedTicketRow("123", "self"), waiting}, []string{"self"})
	model.Selected = 1
	called := ""
	model.Enter = func(name string) tea.Cmd { called = "enter " + name; return nil }
	model.Delete = func(name string) error { called = "delete " + name; return nil }
	model.MarkDone = func(issue string) error { called = "done " + issue; return nil }
	model.Abandon = func(issue string) error { called = "abandon " + issue; return nil }
	presses := map[string][]tea.KeyMsg{
		"enter":  {{Type: tea.KeySpace}},
		"delete": {{Type: tea.KeyRunes, Runes: []rune{'d'}}, {Type: tea.KeyRunes, Runes: []rune{'d'}}},
	}

	for action, keys := range presses {
		got := model
		var cmd tea.Cmd
		for _, key := range keys {
			var next tea.Model
			next, cmd = got.Update(key)
			got = next.(Model)
		}

		if cmd != nil || called != "" || got.AwaitingTicketAction != "" || got.Error != "ticket 902 has no cell" {
			t.Fatalf("%s: cmd = %v, called = %q, awaiting = %q, error = %q", action, cmd != nil, called, got.AwaitingTicketAction, got.Error)
		}
		if len(got.Tickets) != 2 || !strings.Contains(stripANSI(got.View()), "error: ticket 902 has no cell") {
			t.Fatalf("%s: tickets = %#v, view = %q", action, got.Tickets, stripANSI(got.View()))
		}
	}
}

func TestModel_AC1_Cellのない行でaを2回押すと中止を呼び拒否のエラー行を出す(t *testing.T) {
	waiting := query.TicketView{Issue: "902", Title: "テスト二"}
	model := NewModel([]query.TicketView{startedTicketRow("123", "self"), waiting}, []string{"self"})
	model.Selected = 1
	var abandoned []string
	model.Abandon = func(issue string) error {
		abandoned = append(abandoned, issue)
		return errors.New("issue 902 has not started; use paracell dequeue")
	}

	got, _ := pressKey(t, model, 'a')
	got, cmd := pressKey(t, got, 'a')
	updated, _ := got.Update(cmd())
	got = updated.(Model)

	if !reflect.DeepEqual(abandoned, []string{"902"}) || got.Error != "issue 902 has not started; use paracell dequeue" {
		t.Fatalf("abandoned = %#v, error = %q", abandoned, got.Error)
	}
	if len(got.Tickets) != 2 || !got.Tickets[1].HasTicket() {
		t.Fatalf("tickets = %#v", got.Tickets)
	}
}

func TestModelは選択が一覧の範囲外ならenterとdeleteとdoneとabandonを押してもエラー行を出し何もしない(t *testing.T) {
	model := NewModel([]query.TicketView{startedTicketRow("123", "self"), startedTicketRow("456", "self")}, []string{"self"})
	model.Selected = 2
	called := ""
	model.Enter = func(name string) tea.Cmd { called = "enter " + name; return nil }
	model.Delete = func(name string) error { called = "delete " + name; return nil }
	model.MarkDone = func(issue string) error { called = "done " + issue; return nil }
	model.Abandon = func(issue string) error { called = "abandon " + issue; return nil }
	presses := map[string][]tea.KeyMsg{
		"enter":   {{Type: tea.KeySpace}},
		"delete":  {{Type: tea.KeyRunes, Runes: []rune{'d'}}, {Type: tea.KeyRunes, Runes: []rune{'d'}}},
		"done":    {{Type: tea.KeyRunes, Runes: []rune{'m'}}, {Type: tea.KeyRunes, Runes: []rune{'m'}}},
		"abandon": {{Type: tea.KeyRunes, Runes: []rune{'a'}}, {Type: tea.KeyRunes, Runes: []rune{'a'}}},
	}

	for action, keys := range presses {
		got := model
		var cmd tea.Cmd
		for _, key := range keys {
			var next tea.Model
			next, cmd = got.Update(key)
			got = next.(Model)
		}

		if cmd != nil || called != "" || got.AwaitingTicketAction != "" || got.Error != "no tickets available" {
			t.Fatalf("%s: cmd = %v, called = %q, awaiting = %q, error = %q", action, cmd != nil, called, got.AwaitingTicketAction, got.Error)
		}
	}
}

func TestModel_AC1_Cellのないチケットの行でmを押すとdoneの確認を出す(t *testing.T) {
	waiting := query.TicketView{Issue: "902", Title: "テスト二"}
	model := NewModel([]query.TicketView{waiting}, []string{"self"})

	got, cmd := pressKey(t, model, 'm')

	if cmd != nil || got.AwaitingTicketAction != "done" || got.AwaitingTicketIssue != "902" || got.Error != "" {
		t.Fatalf("awaiting = %q %q, error = %q", got.AwaitingTicketAction, got.AwaitingTicketIssue, got.Error)
	}
}

func TestModelはチケット行を選び再読み込みしても同じチケットを選んだままにする(t *testing.T) {
	waiting := query.TicketView{Issue: "902", Title: "テスト二"}
	model := NewModel([]query.TicketView{startedTicketRow("123", "self"), waiting}, []string{"self"})
	model.Reload = func() ([]query.TicketView, error) {
		return []query.TicketView{{Issue: "900", Title: "新規"}, startedTicketRow("123", "self"), waiting}, nil
	}

	moved, _ := pressKey(t, model, 'j')
	next, _ := moved.Update(refreshMsg{})

	if got := next.(Model); moved.Selected != 1 || got.Selected != 2 || got.Tickets[got.Selected].Issue != "902" {
		t.Fatalf("selected before = %d, after = %d", moved.Selected, got.Selected)
	}
}

func TestModelはチケットのないCell行を選び再読み込みしても同じCellを選んだままにする(t *testing.T) {
	forkA := query.TicketView{Cell: &query.CellView{Name: "fork-a", Template: "self", Status: "ready"}}
	forkB := query.TicketView{Cell: &query.CellView{Name: "fork-b", Template: "self", Status: "ready"}}
	model := NewModel([]query.TicketView{forkA, forkB}, []string{"self"})
	model.Reload = func() ([]query.TicketView, error) {
		return []query.TicketView{{Issue: "900", Title: "新規"}, forkB, forkA}, nil
	}

	next, _ := model.Update(refreshMsg{})

	if got := next.(Model); got.Selected != 2 || got.Tickets[got.Selected].Cell.Name != "fork-a" {
		t.Fatalf("selected after = %d", got.Selected)
	}
}
