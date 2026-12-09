package app

import (
	"strings"
	"testing"
)

func TestFactoryコマンドを解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"factory", "--task-queue", "q", "--address", "temporal:7233", "--namespace", "ns"})

	if err != nil {
		t.Fatal(err)
	}
	if cmd.Kind != CommandFactory || cmd.Factory != (FactoryConnection{Address: "temporal:7233", Namespace: "ns", TaskQueue: "q"}) {
		t.Fatalf("command = %+v", cmd)
	}
}

func TestFactoryコマンドは引数なしでも解析できる(t *testing.T) {
	cmd, err := ParseCommand([]string{"factory"})

	if err != nil || cmd.Kind != CommandFactory || cmd.Factory != (FactoryConnection{}) {
		t.Fatalf("command = %+v, err = %v", cmd, err)
	}
}

func TestFactoryコマンドは重複不足未知Optionと空の値をUsageErrorにする(t *testing.T) {
	for _, args := range [][]string{
		{"factory", "--address"},
		{"factory", "--address", "a", "--address", "b"},
		{"factory", "--port", "7233"},
		{"factory", "--namespace", ""},
	} {
		if _, err := ParseCommand(args); err == nil || !strings.Contains(err.Error(), "usage: paracell factory") {
			t.Errorf("ParseCommand(%q) error = %v", args, err)
		}
	}
}

func TestFactoryの接続先はフラグ環境変数既定値の順に決まる(t *testing.T) {
	env := map[string]string{"TEMPORAL_ADDRESS": "env:7233", "TEMPORAL_NAMESPACE": "env-ns"}
	getenv := func(name string) string { return env[name] }

	got := resolveFactoryConnection(FactoryConnection{Namespace: "flag-ns"}, getenv)

	if want := (FactoryConnection{Address: "env:7233", Namespace: "flag-ns", TaskQueue: "paracell-factory"}); got != want {
		t.Fatalf("connection = %+v, want %+v", got, want)
	}
	allEnv := map[string]string{"TEMPORAL_ADDRESS": "env:7233", "TEMPORAL_NAMESPACE": "env-ns", "PARACELL_FACTORY_TASK_QUEUE": "env-q"}
	flags := FactoryConnection{Address: "flag:7233", Namespace: "flag-ns", TaskQueue: "flag-q"}
	if got := resolveFactoryConnection(flags, func(name string) string { return allEnv[name] }); got != flags {
		t.Fatalf("connection with every flag = %+v, want the flags", got)
	}
	queueOnly := func(name string) string { return map[string]string{"PARACELL_FACTORY_TASK_QUEUE": "env-q"}[name] }
	if got := resolveFactoryConnection(FactoryConnection{}, queueOnly); got.TaskQueue != "env-q" {
		t.Fatalf("task queue = %q, want it from PARACELL_FACTORY_TASK_QUEUE", got.TaskQueue)
	}
	if got := resolveFactoryConnection(FactoryConnection{}, func(string) string { return "" }); got != (FactoryConnection{Address: "localhost:7233", Namespace: "default", TaskQueue: "paracell-factory"}) {
		t.Fatalf("default connection = %+v", got)
	}
}

func TestRunはFactory設定ファイルがなければTemporalに接続する前にエラーにする(t *testing.T) {
	root := t.TempDir()

	err := run(t.Context(), []string{"factory", "--address", "127.0.0.1:1"}, root)

	if err == nil || !strings.Contains(err.Error(), "paracell-factory.yaml") {
		t.Fatalf("error = %v, want a missing paracell-factory.yaml error", err)
	}
}
