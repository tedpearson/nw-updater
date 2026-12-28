package main

import (
	"encoding/json"
	. "github.com/tedpearson/nw-updater/v2/common"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeActual puts a fake Actual cli on the path, which logs its arguments, environment and --data
// to the returned directory.
func fakeActual(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	script = `#!/bin/sh
echo "$@" >> "$FAKE_LOG/args"
env > "$FAKE_LOG/env"
` + script
	if err := os.WriteFile(filepath.Join(dir, "actual"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_LOG", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

const workingActual = `
case "$1" in
accounts) echo '[{"id":"a1","name":"Changed","offbudget":true,"closed":false,"balance":10000},
	{"id":"a2","name":"Same","offbudget":true,"closed":false,"balance":500},
	{"id":"a3","name":"Unmapped","offbudget":true,"closed":false,"balance":1}]' ;;
transactions) printf '%s' "$6" > "$FAKE_LOG/data"; echo '"ok"' ;;
esac
`

var testBalances = map[string]AccountBalance{
	"Changed": {Balance: 9975, BalanceDate: time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local)},
	"Same":    {Balance: 500, BalanceDate: time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local)},
}

func testActualBudget(t *testing.T) *ActualBudget {
	return &ActualBudget{
		ApiKey:             "actual_key",
		DataDir:            t.TempDir(),
		ActualBudgetConfig: ActualBudgetConfig{ServerUrl: "http://localhost:5006", SyncId: "sync"},
	}
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestUpdateBalances(t *testing.T) {
	log := fakeActual(t, workingActual)
	t.Setenv("ACTUAL_SESSION_TOKEN_FILE", "/somewhere/else")
	a := testActualBudget(t)
	if err := a.UpdateBalances(testBalances, false); err != nil {
		t.Fatal(err)
	}
	data := read(t, log, "data")
	wantArgs := "accounts list\ntransactions add --account a1 --data " + data + "\n"
	if args := read(t, log, "args"); args != wantArgs {
		t.Errorf("args = %q, want %q", args, wantArgs)
	}
	var transactions []ABTransaction
	if err := json.Unmarshal([]byte(data), &transactions); err != nil {
		t.Fatal(err)
	}
	want := ABTransaction{Amount: -25, PayeeName: "Market Changes", Date: "2026-12-26", Cleared: true,
		Notes: "Entered automatically by nw-updater"}
	if len(transactions) != 1 || transactions[0] != want {
		t.Errorf("transactions = %+v, want one %+v", transactions, want)
	}
	env := read(t, log, "env")
	for _, variable := range []string{"ACTUAL_SERVER_URL=http://localhost:5006", "ACTUAL_SYNC_ID=sync",
		"ACTUAL_SESSION_TOKEN=actual_key", "ACTUAL_DATA_DIR=" + a.DataDir} {
		if !strings.Contains(env, variable+"\n") {
			t.Errorf("environment is missing %s", variable)
		}
	}
	if strings.Contains(env, "ACTUAL_SESSION_TOKEN_FILE") {
		t.Error("inherited ACTUAL_SESSION_TOKEN_FILE was passed on")
	}
}

func TestUpdateBalancesDryRun(t *testing.T) {
	log := fakeActual(t, workingActual)
	if err := testActualBudget(t).UpdateBalances(testBalances, true); err != nil {
		t.Fatal(err)
	}
	if args := read(t, log, "args"); args != "accounts list\n" {
		t.Errorf("args = %q, want only accounts list", args)
	}
}

func TestUpdateBalancesReportsCliErrors(t *testing.T) {
	for command, script := range map[string]string{
		"actual accounts list":                           `echo "Error: went wrong" >&2; exit 1`,
		"actual transactions add --account a1 --data [{": strings.Replace(workingActual, `echo '"ok"'`, `echo "Error: went wrong" >&2; exit 1`, 1),
	} {
		t.Run(command, func(t *testing.T) {
			fakeActual(t, script)
			err := testActualBudget(t).UpdateBalances(testBalances, false)
			if err == nil || !strings.Contains(err.Error(), command) || !strings.Contains(err.Error(), "went wrong") {
				t.Errorf("error = %v, want the command and the cli's error", err)
			}
		})
	}
}
