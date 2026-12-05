package view

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hgsg11/paracell/internal/query"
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
		{Issue: "901", Title: "テスト一", Status: "waiting"},
		{Issue: "902", Title: "テスト二", Status: "waiting", BlockedBy: []string{"901"}},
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
		{Issue: "901", Title: "テスト一", Status: "waiting"},
		{Issue: "902", Title: "テスト二", Status: "waiting", BlockedBy: []string{"901", "903"}},
	}, []string{"self"})

	lines := ticketRowLines(model)

	if got := ticketRowFields(lines[2]); strings.Join(got, " ") != "テスト一 - ready" {
		t.Fatalf("ready row = %q", lines[2])
	}
	if got := ticketRowFields(lines[3]); strings.Join(got, " ") != "テスト二 - wait 901,903" {
		t.Fatalf("waiting row = %q", lines[3])
	}
}

func TestModel_AC3_実装中とレビュー中とマージ済みと実装対象外をそれぞれの略称で出す(t *testing.T) {
	var tickets []query.TicketView
	for _, status := range []string{"implementing", "in_review", "merged", "excluded"} {
		row := implementingTicketRow(status, "self")
		row.Status = status
		tickets = append(tickets, row)
	}
	model := NewModel(tickets, []string{"self"})

	lines := ticketRowLines(model)

	for i, want := range []string{"impl", "review", "merged", "exclude"} {
		if fields := ticketRowFields(lines[2+i]); len(fields) < 3 || fields[2] != want {
			t.Fatalf("row %d = %q, want status %q", i, lines[2+i], want)
		}
	}
}

func TestModel_AC5_チケットのないCellをCell名とテンプレートとステータスのハイフンで出す(t *testing.T) {
	forked := query.TicketView{Cell: &query.CellView{Name: "fork-500", Label: "stale-label", Template: "self", Status: "ready"}}
	model := NewModel([]query.TicketView{implementingTicketRow("123", "self"), forked}, []string{"self"})

	lines := ticketRowLines(model)

	if fields := ticketRowFields(lines[3]); strings.Join(fields, " ") != "fork-500 self -" {
		t.Fatalf("forked row = %q", lines[3])
	}
}

func TestModel_AC6_Cellのない行でenterとdeleteとmergedとabandonを押すとエラー行を出し何もしない(t *testing.T) {
	waiting := query.TicketView{Issue: "902", Title: "テスト二", Status: "waiting", BlockedBy: []string{"901"}}
	model := NewModel([]query.TicketView{implementingTicketRow("123", "self"), waiting}, []string{"self"})
	model.Selected = 1
	called := ""
	model.Enter = func(name string) tea.Cmd { called = "enter " + name; return nil }
	model.Delete = func(name string) error { called = "delete " + name; return nil }
	model.MarkMerged = func(name string) error { called = "merged " + name; return nil }
	model.MarkAbandoned = func(name string) error { called = "abandon " + name; return nil }
	presses := map[string][]tea.KeyMsg{
		"enter":   {{Type: tea.KeySpace}},
		"delete":  {{Type: tea.KeyRunes, Runes: []rune{'d'}}, {Type: tea.KeyRunes, Runes: []rune{'d'}}},
		"merged":  {{Type: tea.KeyRunes, Runes: []rune{'m'}}, {Type: tea.KeyRunes, Runes: []rune{'m'}}},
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

		if cmd != nil || called != "" || got.AwaitingProgress != "" || got.Error != "ticket 902 has no cell" {
			t.Fatalf("%s: cmd = %v, called = %q, awaiting = %q, error = %q", action, cmd != nil, called, got.AwaitingProgress, got.Error)
		}
		if len(got.Tickets) != 2 || !strings.Contains(stripANSI(got.View()), "error: ticket 902 has no cell") {
			t.Fatalf("%s: tickets = %#v, view = %q", action, got.Tickets, stripANSI(got.View()))
		}
	}
}

func TestModelは選択が一覧の範囲外ならenterとdeleteとmergedとabandonを押してもエラー行を出し何もしない(t *testing.T) {
	model := NewModel([]query.TicketView{implementingTicketRow("123", "self"), implementingTicketRow("456", "self")}, []string{"self"})
	model.Selected = 2
	called := ""
	model.Enter = func(name string) tea.Cmd { called = "enter " + name; return nil }
	model.Delete = func(name string) error { called = "delete " + name; return nil }
	model.MarkMerged = func(name string) error { called = "merged " + name; return nil }
	model.MarkAbandoned = func(name string) error { called = "abandon " + name; return nil }
	presses := map[string][]tea.KeyMsg{
		"enter":   {{Type: tea.KeySpace}},
		"delete":  {{Type: tea.KeyRunes, Runes: []rune{'d'}}, {Type: tea.KeyRunes, Runes: []rune{'d'}}},
		"merged":  {{Type: tea.KeyRunes, Runes: []rune{'m'}}, {Type: tea.KeyRunes, Runes: []rune{'m'}}},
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

		if cmd != nil || called != "" || got.AwaitingProgress != "" || got.Error != "no tickets available" {
			t.Fatalf("%s: cmd = %v, called = %q, awaiting = %q, error = %q", action, cmd != nil, called, got.AwaitingProgress, got.Error)
		}
	}
}

func TestModelはチケット行を選び再読み込みしても同じチケットを選んだままにする(t *testing.T) {
	waiting := query.TicketView{Issue: "902", Title: "テスト二", Status: "waiting"}
	model := NewModel([]query.TicketView{implementingTicketRow("123", "self"), waiting}, []string{"self"})
	model.Reload = func() ([]query.TicketView, error) {
		return []query.TicketView{{Issue: "900", Title: "新規", Status: "waiting"}, implementingTicketRow("123", "self"), waiting}, nil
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
		return []query.TicketView{{Issue: "900", Title: "新規", Status: "waiting"}, forkB, forkA}, nil
	}

	next, _ := model.Update(refreshMsg{})

	if got := next.(Model); got.Selected != 2 || got.Tickets[got.Selected].Cell.Name != "fork-a" {
		t.Fatalf("selected after = %d", got.Selected)
	}
}
