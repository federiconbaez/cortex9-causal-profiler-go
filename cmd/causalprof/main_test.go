package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/adapters/jsonstore"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/app"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

func cli(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRunProfilesAPackageEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("mide tiempos reales")
	}
	code, out, errs := cli("run", "-speedups", "30", "-reps", "1", "-run", "TestCausalPipeline", "-json", "../../examples/pipeline")
	if code != 0 {
		t.Fatalf("código %d: %s", code, errs)
	}
	var reps []app.TestReport
	if err := json.Unmarshal([]byte(out), &reps); err != nil || len(reps) != 1 {
		t.Fatalf("JSON %v: %s", err, out)
	}
	if c := reps[0].Curves[0]; c.Region != "score" || c.Points[1].Gain < 0.2 {
		t.Fatalf("score es el cuello de botella: %+v", reps[0].Curves)
	}
}

func TestNoProfiledTestsExitsOne(t *testing.T) {
	code, out, errs := cli("run", "-reps", "1", "-run", "TestBuildsPages", "-json", "../../examples/forkjoin")
	if code != 1 || strings.TrimSpace(out) != "[]" || !strings.Contains(errs, "ningún test llamó a causal.Profile") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
}

func TestReportPrintsRankingAndAdvice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	ms := time.Millisecond
	rec := ports.Record{Test: "TestX", Runs: []causal.Run{
		{Wall: 100 * ms, Progress: 10},
		{Region: "hot", Speedup: 0.1, Wall: 110 * ms, Delay: 20 * ms, Progress: 10},
		{Region: "cold", Speedup: 0.1, Wall: 120 * ms, Delay: 20 * ms, Progress: 10},
	}}
	if err := (jsonstore.File{Path: path}).Append(rec); err != nil {
		t.Fatal(err)
	}
	code, out, _ := cli("report", path)
	for _, want := range []string{"TestX", "+10%", "hot                   1.00   10.0%", "cold                  0.00    0.0%", "optimizá primero hot"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	if code != 0 {
		t.Fatalf("código %d", code)
	}
	flat := ports.Record{Test: "TestFlat", Runs: []causal.Run{{Wall: 100 * ms, Progress: 10}, {Region: "x", Speedup: 0.2, Wall: 120 * ms, Delay: 20 * ms, Progress: 10}}}
	flatPath := filepath.Join(t.TempDir(), "flat.jsonl")
	_ = (jsonstore.File{Path: flatPath}).Append(flat)
	if _, out, _ := cli("report", flatPath); !strings.Contains(out, "ninguna región está en el camino crítico") {
		t.Fatalf("sin camino crítico:\n%s", out)
	}
}

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{
		{}, {"nada"}, {"run"}, {"run", "-speedups", "0", "./x"}, {"run", "-speedups", "abc", "./x"},
		{"run", "-reps", "0", "./x"}, {"report"}, {"report", "/no/existe.jsonl"},
	} {
		if code, _, _ := cli(args...); code != 2 {
			t.Errorf("%v: código %d, esperaba 2", args, code)
		}
	}
	if code, out, _ := cli("--help"); code != 0 || !strings.Contains(out, "causalprof run") {
		t.Fatal("ayuda")
	}
}
