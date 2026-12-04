package jsonstore

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

func TestAppendAndLoad(t *testing.T) {
	f := File{Path: filepath.Join(t.TempDir(), "runs.jsonl")}
	recs := []ports.Record{
		{Test: "A", Runs: []causal.Run{{Wall: time.Second, Delay: time.Millisecond, Progress: 3}}},
		{Test: "B", Runs: []causal.Run{{Region: "x", Speedup: 0.2, Wall: 2 * time.Second, Progress: 4}}},
	}
	for _, r := range recs {
		if err := f.Append(r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.Load()
	if err != nil || !reflect.DeepEqual(got, recs) {
		t.Fatalf("%+v %v", got, err)
	}
	if err := os.WriteFile(f.Path, []byte("{\"test\":\"A\"}\n\nno es json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(); err == nil || !strings.Contains(err.Error(), "runs.jsonl:3") {
		t.Fatalf("el error debe ubicar la línea: %v", err)
	}
	if err := (File{Path: filepath.Join(t.TempDir(), "no", "existe")}).Append(recs[0]); err == nil {
		t.Fatal("directorio inexistente")
	}
}
