package output

import (
	"strings"
	"testing"

	"github.com/hgsg11/paracell/internal/query"
)

const listHeader = "CELL\tTEMPLATE\tCREATION\tSTATUS\tPROGRESS\tPR\tFAILED_STAGE\tLAST_ERROR\n"

func outputCell(issue string, templateName string, title string) query.CellView {
	label := title
	if label == "" {
		label = issue
	}
	return query.CellView{Name: issue, Label: label, Template: templateName, Status: "ready", Progress: "implementing", CreationStatus: "ready"}
}

func TestFormatCellListはNameとTemplateを表で出力する(t *testing.T) {
	cells := []query.CellView{
		outputCell("123", "default", ""),
		outputCell("456", "webapp", ""),
	}

	got := FormatCellList(cells)
	want := listHeader +
		"123\tdefault\tready\tready\timplementing\t-\t-\t-\n" +
		"456\twebapp\tready\tready\timplementing\t-\t-\t-\n"

	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatCellListは空一覧でもヘッダーを出力する(t *testing.T) {
	if got := FormatCellList(nil); got != listHeader {
		t.Fatalf("output = %q, want %q", got, listHeader)
	}
	if got := FormatCellList([]query.CellView{}); got != listHeader {
		t.Fatalf("output = %q, want %q", got, listHeader)
	}
}

func TestFormatCellListはFailed工程と単一行に整形したErrorを出力する(t *testing.T) {
	cell := outputCell("123", "webapp", "")
	cell.CreationStatus, cell.FailedStage, cell.LastError = "failed", "containers", "docker failed\nport already used\ttry another"

	got := FormatCellList([]query.CellView{cell})
	if !strings.Contains(got, "failed\tready\timplementing\t-\tcontainers\tdocker failed port already used try another") {
		t.Fatalf("output = %q", got)
	}
}

func TestFormatCellListは長いErrorを120文字に切り詰め空のErrorはハイフンにする(t *testing.T) {
	long := outputCell("123", "webapp", "")
	long.CreationStatus, long.FailedStage, long.LastError = "failed", "workspace", strings.Repeat("あ", 130)
	empty := outputCell("456", "webapp", "")
	empty.CreationStatus, empty.FailedStage = "failed", "source"

	lines := strings.Split(strings.TrimSuffix(FormatCellList([]query.CellView{long, empty}), "\n"), "\n")
	if want := "123\twebapp\tfailed\tready\timplementing\t-\tworkspace\t" + strings.Repeat("あ", 119) + "…"; lines[1] != want {
		t.Fatalf("line = %q, want %q", lines[1], want)
	}
	if want := "456\twebapp\tfailed\tready\timplementing\t-\tsource\t-"; lines[2] != want {
		t.Fatalf("line = %q, want %q", lines[2], want)
	}
}

func TestFormatCellListはPendingと進み具合と作成中を出力し失敗以外の段階は出さない(t *testing.T) {
	cell := outputCell("123", "webapp", "")
	cell.Status, cell.Progress, cell.CreationStatus = "pending", "merged", "creating"
	unknown := outputCell("456", "webapp", "")
	unknown.Status, unknown.Progress = "", ""

	got := FormatCellList([]query.CellView{cell, unknown})
	want := listHeader +
		"123\twebapp\tcreating\tpending\tmerged\t-\t-\t-\n" +
		"456\twebapp\tready\tready\t-\t-\t-\t-\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatCellListはチケットのタイトルをCell名より優先する(t *testing.T) {
	cells := []query.CellView{
		outputCell("123", "default", "PostgreSQL案"),
		outputCell("456", "webapp", ""),
	}

	got := FormatCellList(cells)
	want := listHeader +
		"PostgreSQL案\tdefault\tready\tready\timplementing\t-\t-\t-\n" +
		"456\twebapp\tready\tready\timplementing\t-\t-\t-\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatCellListはレビュー中のPR番号を出力する(t *testing.T) {
	cell := outputCell("123", "default", "")
	cell.Progress, cell.PullRequests = "in_review", []string{"180", "181"}

	if got, want := FormatCellList([]query.CellView{cell}), listHeader+"123\tdefault\tready\tready\tin_review\t#180,#181\t-\t-\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatUndecidedReviewsは人が選ぶコマンドを出す(t *testing.T) {
	got := FormatUndecidedReviews([]string{"123"})
	if !strings.Contains(got, "WARNING: cell 123") || !strings.Contains(got, "paracell merged 123") || !strings.Contains(got, "paracell abandon 123") {
		t.Fatalf("output = %q", got)
	}
	if FormatUndecidedReviews(nil) != "" {
		t.Fatal("no warning expected")
	}
}

func TestFormatCellList_AC11_チケットのタイトルを40文字で省略して出す(t *testing.T) {
	cell := outputCell("123", "webapp", strings.Repeat("あ", 50))

	got := FormatCellList([]query.CellView{cell})

	if want := strings.Repeat("あ", 39) + "…\twebapp\t"; !strings.Contains(got, want) {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestFormatCellList_AC11_40文字のタイトルはそのまま41文字のタイトルは39文字と省略記号にする(t *testing.T) {
	forty, fortyOne := strings.Repeat("あ", 40), strings.Repeat("い", 41)

	got := FormatCellList([]query.CellView{outputCell("1", "webapp", forty), outputCell("2", "webapp", fortyOne)})

	if want := "\n" + forty + "\twebapp\t"; !strings.Contains(got, want) {
		t.Fatalf("40 characters: output = %q, want %q", got, want)
	}
	if want := "\n" + strings.Repeat("い", 39) + "…\twebapp\t"; !strings.Contains(got, want) {
		t.Fatalf("41 characters: output = %q, want %q", got, want)
	}
}
