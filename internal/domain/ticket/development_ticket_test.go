package ticket

import (
	"strings"
	"testing"
)

func TestNewDevelopmentTicket_AC1_空白を詰めたタイトルで状態を持たない未保存チケットを作る(t *testing.T) {
	created, err := NewDevelopmentTicket("t1", "197", "  開発チケットを\t導入する\n")

	if err != nil {
		t.Fatal(err)
	}
	if created != (DevelopmentTicket{ID: "t1", Issue: "197", Title: "開発チケットを 導入する"}) {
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
	restored, err := DevelopmentTicketFactory{}.Restore("t1", "197", "a\x1b[31mb\u202ec\td", 1)

	if err != nil {
		t.Fatal(err)
	}
	if restored.Title != "a\ufffd[31mb\ufffdc d" {
		t.Fatalf("title = %q", restored.Title)
	}
}

func TestDevelopmentTicketFactoryRestoreは保存値を検証して戻す(t *testing.T) {
	restored, err := DevelopmentTicketFactory{}.Restore("t1", "197", "title", 3)

	if err != nil {
		t.Fatal(err)
	}
	if restored != (DevelopmentTicket{ID: "t1", Issue: "197", Title: "title", Version: 3}) {
		t.Fatalf("ticket = %#v", restored)
	}
	for name, input := range map[string]struct {
		title   string
		version uint64
	}{
		"title":   {" ", 1},
		"version": {"title", 0},
	} {
		if _, err := (DevelopmentTicketFactory{}).Restore("t1", "197", input.title, input.version); err == nil {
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

func TestFindIssueTicketはissueで探しないissueでは見つけない(t *testing.T) {
	tickets := []DevelopmentTicket{{ID: "t1", Issue: "1"}, {ID: "t2", Issue: "2"}}

	found, ok := FindIssueTicket(tickets, "2")
	_, missing := FindIssueTicket(tickets, "3")

	if !ok || found.ID != "t2" || missing {
		t.Fatalf("found = %#v, ok = %v, missing = %v", found, ok, missing)
	}
}

func TestWithoutTicketはIDのチケットを除いた新しい一覧を返す(t *testing.T) {
	tickets := []DevelopmentTicket{{ID: "t1", Issue: "1"}, {ID: "t2", Issue: "2"}}

	kept := WithoutTicket(tickets, "t1")

	if len(kept) != 1 || kept[0].ID != "t2" || len(tickets) != 2 {
		t.Fatalf("kept = %#v, tickets = %#v", kept, tickets)
	}
}
