package ticket

import (
	"strings"
	"testing"
)

func TestNewDevelopmentTicketは空白を詰めたタイトルで実装待機の未保存チケットを作る(t *testing.T) {
	created, err := NewDevelopmentTicket("t1", "197", "  開発チケットを\t導入する\n")

	if err != nil {
		t.Fatal(err)
	}
	if created != (DevelopmentTicket{ID: "t1", Issue: "197", Title: "開発チケットを 導入する", Status: Waiting}) {
		t.Fatalf("ticket = %#v", created)
	}
}

func TestNewDevelopmentTicketは長いタイトルも受け付け空のタイトルとIDとissueなしを拒否する(t *testing.T) {
	long := strings.Repeat("あ", 500)

	created, err := NewDevelopmentTicket("t1", "1", long)

	if err != nil || created.Title != long {
		t.Fatalf("long title: %v", err)
	}
	for _, input := range [][3]string{{"t1", "1", ""}, {"t1", "1", " \t\n"}, {"", "1", "title"}, {"t1", "", "title"}} {
		if _, err := NewDevelopmentTicket(input[0], input[1], input[2]); err == nil {
			t.Fatalf("NewDevelopmentTicket(%q, %q, %q) returned no error", input[0], input[1], input[2])
		}
	}
}

func TestNewDevelopmentTicketは端末の制御文字と書式文字を含むタイトルを拒否する(t *testing.T) {
	for _, title := range []string{"title\x1b[2Jspoof", "bell\a", "c1\u009btitle", "bidi\u202eevil", "zero\u200bwidth"} {
		_, err := NewDevelopmentTicket("t1", "1", title)

		if err == nil {
			t.Fatalf("NewDevelopmentTicket(%q) returned no error", title)
		}
	}
}

func TestDevelopmentTicketFactoryRestoreは保存済みタイトルの制御文字と書式文字を置き換えて読む(t *testing.T) {
	restored, err := DevelopmentTicketFactory{}.Restore("t1", "197", "a\x1b[31mb\u202ec\td", "waiting", 1)

	if err != nil {
		t.Fatal(err)
	}
	if restored.Title != "a\ufffd[31mb\ufffdc d" {
		t.Fatalf("title = %q", restored.Title)
	}
}

func TestDevelopmentTicket_AC1_ステータスは決めた遷移だけで変わる(t *testing.T) {
	moves := map[TicketStatus]func(*DevelopmentTicket) error{
		Implementing: (*DevelopmentTicket).Implementing,
		InReview:     (*DevelopmentTicket).InReview,
		Merged:       (*DevelopmentTicket).Merged,
		Excluded:     (*DevelopmentTicket).Excluded,
	}
	allowed := map[[2]TicketStatus]bool{
		{Waiting, Implementing}:  true,
		{Waiting, Excluded}:      true,
		{Implementing, InReview}: true,
		{Implementing, Merged}:   true,
		{Implementing, Excluded}: true,
		{InReview, Implementing}: true,
		{InReview, Merged}:       true,
		{InReview, Excluded}:     true,
	}
	for _, from := range []TicketStatus{Waiting, Implementing, InReview, Merged, Excluded} {
		for to, move := range moves {
			subject := DevelopmentTicket{ID: "t1", Issue: "1", Title: "title", Status: from}

			err := move(&subject)

			if allowed[[2]TicketStatus{from, to}] {
				if err != nil || subject.Status != to {
					t.Fatalf("%s -> %s: err = %v, status = %s", from, to, err, subject.Status)
				}
				continue
			}
			if err == nil || subject.Status != from {
				t.Fatalf("%s -> %s: err = %v, status = %s, want rejected", from, to, err, subject.Status)
			}
		}
	}
}

func TestDevelopmentTicket_AC1_終端のステータスからはどこにも移れない(t *testing.T) {
	for _, terminal := range []TicketStatus{Merged, Excluded} {
		subject := DevelopmentTicket{ID: "t1", Issue: "1", Title: "title", Status: terminal}

		errs := []error{subject.Implementing(), subject.InReview(), subject.Merged(), subject.Excluded()}

		for _, err := range errs {
			if err == nil || !strings.Contains(err.Error(), "cannot move") {
				t.Fatalf("%s: error = %v", terminal, err)
			}
		}
		if subject.Status != terminal || subject.IsOpen() || !terminal.IsTerminal() {
			t.Fatalf("%s: ticket = %#v", terminal, subject)
		}
	}
}

func TestTicketStatusIsTerminalはマージ済みと実装対象外だけを終端にする(t *testing.T) {
	for status, want := range map[TicketStatus]bool{Waiting: false, Implementing: false, InReview: false, Merged: true, Excluded: true} {
		if got := status.IsTerminal(); got != want {
			t.Fatalf("%s: IsTerminal = %v, want %v", status, got, want)
		}
	}
}

func TestDevelopmentTicketFactoryRestoreは保存値を検証して戻す(t *testing.T) {
	restored, err := DevelopmentTicketFactory{}.Restore("t1", "197", "title", "in_review", 3)

	if err != nil {
		t.Fatal(err)
	}
	if restored != (DevelopmentTicket{ID: "t1", Issue: "197", Title: "title", Status: InReview, Version: 3}) {
		t.Fatalf("ticket = %#v", restored)
	}
	for name, input := range map[string]struct {
		status  string
		title   string
		version uint64
	}{
		"status":  {"done", "title", 1},
		"title":   {"waiting", " ", 1},
		"version": {"waiting", "title", 0},
	} {
		if _, err := (DevelopmentTicketFactory{}).Restore("t1", "197", input.title, input.status, input.version); err == nil {
			t.Fatalf("%s: invalid value accepted", name)
		}
	}
}

func TestFindTicketはIDで探し空のIDでは見つけない(t *testing.T) {
	tickets := []DevelopmentTicket{{ID: "t1", Issue: "1"}, {ID: "t2", Issue: "2"}}

	found, ok := FindTicket(tickets, "t2")
	_, emptyFound := FindTicket(tickets, "")

	if !ok || found.Issue != "2" || emptyFound {
		t.Fatalf("found = %#v, ok = %v, empty = %v", found, ok, emptyFound)
	}
}
