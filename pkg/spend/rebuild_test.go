package spend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

func taskWithCalls(t *testing.T, root, id string, spec task.Spec, calls ...Call) task.Dir {
	t.Helper()
	dir := task.Dir(filepath.Join(root, id))
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	if err := spec.Write(dir); err != nil {
		t.Fatal(err)
	}
	var text []byte
	for _, call := range calls {
		line, err := json.Marshal(call)
		if err != nil {
			t.Fatal(err)
		}
		text = append(append(text, line...), '\n')
	}
	if err := os.WriteFile(dir.OutFile("proxy.jsonl"), text, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A server that restarts in the middle of a month still refuses a team that
// spent its cap before the restart.
func TestARestartedServerRemembersWhatATeamSpent(t *testing.T) {
	root := t.TempDir()
	spec := task.Spec{Brief: "b", Repo: "r", Check: []string{"true"}, Harness: "h", Team: "platform"}
	taskWithCalls(t, root, "earlier", spec, answered(0.7, september))
	taskWithCalls(t, root, "later", spec, answered(0.4, september))

	ledger, err := Rebuild(root, fixturePolicy())
	if err != nil {
		t.Fatal(err)
	}
	ledger.now = func() time.Time { return september }
	if _, refusal := ledger.Allow(t.Context(), "later", Ask{Model: "fixture-model"}); refusal == nil || refusal.Cap != "team" {
		t.Fatalf("refusal %+v", refusal)
	}
}

func TestAHalfWrittenLineIsPassedOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy.jsonl")
	os.WriteFile(path, []byte(`{"path":"/v1/models","status":200,"atUnix":1}`+"\n"+`{"path":"/v1/chat`), 0o644)
	calls, err := ReadCalls(path)
	if err != nil || len(calls) != 1 {
		t.Fatalf("calls %+v, %v", calls, err)
	}
}

// The record outlives a run, so a refusal from an earlier run of the same
// directory must not be read as this run's.
func TestTheCapThatStoppedARunIsTheFirstRefusalSinceItStarted(t *testing.T) {
	root := t.TempDir()
	spec := task.Spec{Brief: "b", Repo: "r", Check: []string{"true"}, Harness: "h"}
	old := RefusedCall("/v1/chat/completions", "m", september.Unix()-60, &Refusal{Cap: "team", Reason: "then"})
	first := RefusedCall("/v1/chat/completions", "m", september.Unix()+5, &Refusal{Cap: "job", Reason: "now"})
	again := RefusedCall("/v1/chat/completions", "m", september.Unix()+6, &Refusal{Cap: "team", Reason: "later"})
	dir := taskWithCalls(t, root, "a-job", spec, old, answered(1, september), first, again)

	stop, err := Stopped(dir.OutFile("proxy.jsonl"), september.Unix())
	if err != nil || stop == nil || stop.Reason != "now" {
		t.Fatalf("stop %+v, %v", stop, err)
	}
	if none, err := Stopped(dir.OutFile("proxy.jsonl"), september.Unix()+60); err != nil || none != nil {
		t.Fatalf("a run after every refusal was stopped by %+v, %v", none, err)
	}
}

// The proxy once wrote its lines without a time. They belong to the run that
// wrote them, not to January 1970.
func TestALineWithNoTimeIsDatedByItsFile(t *testing.T) {
	root := t.TempDir()
	dir := task.Dir(filepath.Join(root, "old"))
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	if err := (task.Spec{Brief: "b", Harness: "opencode"}).Write(dir); err != nil {
		t.Fatal(err)
	}
	record := dir.OutFile("proxy.jsonl")
	if err := os.WriteFile(record, []byte(`{"path":"/v1/chat/completions","status":200,"credential":"old"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	then := time.Date(2026, 9, 26, 14, 11, 0, 0, time.UTC)
	if err := os.Chtimes(record, then, then); err != nil {
		t.Fatal(err)
	}
	ledger, err := Rebuild(root, Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if months := ledger.Months(); len(months) != 1 || months[0] != "2026-09" {
		t.Errorf("months %v", months)
	}
}

func TestACallCountedBeforeItsModelHadAPriceIsPricedOnRebuild(t *testing.T) {
	root := t.TempDir()
	in, out := int64(1_000_000), int64(0)
	taskWithCalls(t, root, "early", task.Spec{Brief: "b"}, Call{Path: "/v1/chat/completions", Status: 200,
		AtUnix: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC).Unix(), Model: "deepseek-flash", Credential: "deepseek",
		InputTokens: &in, OutputTokens: &out})
	ledger, err := Rebuild(root, Policy{Prices: map[string]Price{"deepseek-flash": deepseekFlash()}})
	if err != nil {
		t.Fatal(err)
	}
	if total := ledger.Report("2026-09").Total; total.Unmeasured != 0 || !near(total.USD, 0.15) {
		t.Errorf("total %+v", total)
	}
}

// A person's own spend is the tasks they may see and nothing else, so a report
// read back for them cannot carry somebody else's cost.
func TestOnlyTheTasksAskedForAreReadBack(t *testing.T) {
	root := t.TempDir()
	spec := task.Spec{Brief: "b", Repo: "r", Check: []string{"true"}, Harness: "h", Team: "platform"}
	taskWithCalls(t, root, "mine", spec, answered(0.7, september))
	taskWithCalls(t, root, "theirs", spec, answered(0.4, september))

	ledger, err := RebuildWhere(root, fixturePolicy(), func(id string) bool { return id == "mine" })
	if err != nil {
		t.Fatal(err)
	}
	report := ledger.Report(september.Format("2006-01"))
	if report.Total.USD != 0.7 {
		t.Errorf("the total is %v, want only the one job's 0.7", report.Total.USD)
	}
	if len(report.Tasks) != 1 || report.Tasks[0].Name != "mine" {
		t.Errorf("jobs %+v, want only mine", report.Tasks)
	}
}
