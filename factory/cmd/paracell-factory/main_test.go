package main

import (
	"os"
	"strings"
	"testing"
)

func TestParseConnection_フラグで接続先を受け取る(t *testing.T) {
	flags, err := parseConnection([]string{"--task-queue", "q", "--address", "temporal:7233", "--namespace", "ns"})

	if err != nil {
		t.Fatal(err)
	}
	if flags != (Connection{Address: "temporal:7233", Namespace: "ns", TaskQueue: "q"}) {
		t.Fatalf("flags = %+v", flags)
	}
}

func TestParseConnection_引数なしでも受け付ける(t *testing.T) {
	flags, err := parseConnection(nil)

	if err != nil || flags != (Connection{}) {
		t.Fatalf("flags = %+v, err = %v", flags, err)
	}
}

func TestParseConnection_重複不足未知のフラグと空の値をusageのエラーにする(t *testing.T) {
	for _, args := range [][]string{
		{"--address"},
		{"--address", "a", "--address", "b"},
		{"--port", "7233"},
		{"--namespace", ""},
	} {
		if _, err := parseConnection(args); err == nil || !strings.Contains(err.Error(), "usage: paracell-factory") {
			t.Errorf("parseConnection(%q) error = %v", args, err)
		}
	}
}

func TestResolveConnection_接続先はフラグ環境変数既定値の順に決まる(t *testing.T) {
	env := map[string]string{"TEMPORAL_ADDRESS": "env:7233", "TEMPORAL_NAMESPACE": "env-ns"}
	getenv := func(name string) string { return env[name] }

	got := resolveConnection(Connection{Namespace: "flag-ns"}, getenv)

	if want := (Connection{Address: "env:7233", Namespace: "flag-ns", TaskQueue: "paracell-factory"}); got != want {
		t.Fatalf("connection = %+v, want %+v", got, want)
	}
	allEnv := map[string]string{"TEMPORAL_ADDRESS": "env:7233", "TEMPORAL_NAMESPACE": "env-ns", "PARACELL_FACTORY_TASK_QUEUE": "env-q"}
	flags := Connection{Address: "flag:7233", Namespace: "flag-ns", TaskQueue: "flag-q"}
	if got := resolveConnection(flags, func(name string) string { return allEnv[name] }); got != flags {
		t.Fatalf("connection with every flag = %+v, want the flags", got)
	}
	queueOnly := func(name string) string { return map[string]string{"PARACELL_FACTORY_TASK_QUEUE": "env-q"}[name] }
	if got := resolveConnection(Connection{}, queueOnly); got.TaskQueue != "env-q" {
		t.Fatalf("task queue = %q, want it from PARACELL_FACTORY_TASK_QUEUE", got.TaskQueue)
	}
	if got := resolveConnection(Connection{}, func(string) string { return "" }); got != (Connection{Address: "localhost:7233", Namespace: "default", TaskQueue: "paracell-factory"}) {
		t.Fatalf("default connection = %+v", got)
	}
}

func TestRun_設定ファイルがなければTemporalに接続する前にエラーにする(t *testing.T) {
	root := t.TempDir()

	err := run(t.Context(), []string{"--address", "127.0.0.1:1"}, root)

	if err == nil || !strings.Contains(err.Error(), "paracell-factory.yaml") {
		t.Fatalf("error = %v, want a missing paracell-factory.yaml error", err)
	}
}

func TestRun_不正なフラグは設定ファイルを読む前にusageのエラーにする(t *testing.T) {
	err := run(t.Context(), []string{"--port", "7233"}, t.TempDir())

	if err == nil || !strings.Contains(err.Error(), "usage: paracell-factory") {
		t.Fatalf("error = %v, want the usage", err)
	}
}

func TestReadme_AC12_起動のしかたとparacell_factoryからの移り方を書いている(t *testing.T) {
	content, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(content)

	startup, _, _ := strings.Cut(after(readme, "## 起動する\n"), "\n## ")
	migration, _, _ := strings.Cut(after(readme, "## `paracell factory` から移る\n"), "\n## ")

	if !strings.Contains(startup, "```sh\n   paracell-factory\n   ```") {
		t.Errorf("the startup section does not show the paracell-factory command:\n%s", startup)
	}
	for _, step := range []string{
		`temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"'`,
		"終わるのを待つ",
		`temporal workflow terminate --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"'`,
		"終了させたチケットは人が仕上げる",
	} {
		if !strings.Contains(migration, step) {
			t.Errorf("the migration section does not contain %q", step)
		}
	}
}

func after(text string, heading string) string {
	_, rest, found := strings.Cut(text, heading)
	if !found {
		return ""
	}
	return rest
}
