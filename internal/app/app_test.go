package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

// fakeInstrument simula un programa cuyo período efectivo baja linealmente al acelerar "hot".
type fakeInstrument struct {
	region   string
	speedup  float64
	regions  []string
	progress int
	log      []string
}

func (f *fakeInstrument) Start(region string, speedup float64) {
	f.region, f.speedup = region, speedup
	f.log = append(f.log, region)
}

func (f *fakeInstrument) Stop() (time.Duration, time.Duration, int) {
	wall, delay := 100*time.Millisecond, time.Duration(0)
	if f.region == "hot" {
		delay = time.Duration(f.speedup * float64(100*time.Millisecond))
	}
	return wall, delay, f.progress
}

func (f *fakeInstrument) Regions() []string { return f.regions }

type memStore struct{ recs []ports.Record }

func (m *memStore) Append(r ports.Record) error { m.recs = append(m.recs, r); return nil }
func (m *memStore) Load() ([]ports.Record, error) {
	if m.recs == nil {
		return nil, errors.New("vacío")
	}
	return m.recs, nil
}

func TestExperimentInterleavesAndProfiles(t *testing.T) {
	inst := &fakeInstrument{regions: []string{"cold", "hot"}, progress: 10}
	store := &memStore{}
	curves, err := Profile(inst, store, "TestX", func() {}, Options{Speedups: []float64{0.2}, Reps: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(inst.log, ","); got != ",,cold,hot,,cold,hot" {
		t.Fatalf("orden de corridas %q: calentamiento y repeticiones intercaladas", got)
	}
	if curves[0].Region != "hot" || curves[0].Points[1].Gain < 0.199 || curves[1].Slope != 0 {
		t.Fatalf("curvas %+v", curves)
	}
	reps, err := Report(store)
	if err != nil || len(reps) != 1 || reps[0].Test != "TestX" {
		t.Fatalf("reporte %+v %v", reps, err)
	}
}

func TestExperimentRejectsBadSetups(t *testing.T) {
	cases := map[string]struct {
		inst *fakeInstrument
		o    Options
	}{
		"fuera de (0, 1)":       {&fakeInstrument{regions: []string{"a"}, progress: 1}, Options{Speedups: []float64{1.5}}},
		"ninguna causal.Region": {&fakeInstrument{progress: 1}, Options{}},
		"no marcó progreso":     {&fakeInstrument{regions: []string{"a"}}, Options{}},
	}
	for want, c := range cases {
		if _, err := Experiment(c.inst, func() {}, c.o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("esperaba %q, obtuve %v", want, err)
		}
	}
	runs, err := Experiment(&fakeInstrument{regions: []string{"a", "b"}, progress: 1}, func() {}, Options{Regions: []string{"b"}})
	if err != nil || len(runs) != 1+len(DefaultSpeedups) || runs[1].Region != "b" {
		t.Fatalf("regiones elegidas y aceleraciones por defecto: %+v %v", runs, err)
	}
	if _, err := Report(&memStore{recs: []ports.Record{{Test: "T", Runs: []causal.Run{{Region: "a", Speedup: 0.1, Progress: 1}}}}}); err == nil {
		t.Fatal("un registro sin línea de base es un error")
	}
}

type fakeRunner struct {
	env []string
	err error
}

func (f *fakeRunner) Run(pkg, run string, env []string) (string, error) {
	f.env = env
	return "salida", f.err
}

func TestRunPackagePassesConfiguration(t *testing.T) {
	r := &fakeRunner{}
	store := &memStore{recs: []ports.Record{{Test: "T", Runs: []causal.Run{{Progress: 1, Wall: time.Second}}}}}
	reps, out, err := RunPackage(r, store, "/tmp/x.jsonl", "./p", "", Options{Speedups: []float64{0.1, 0.25}, Reps: 2})
	if err != nil || out != "salida" || len(reps) != 1 {
		t.Fatalf("%v %q %+v", err, out, reps)
	}
	if got := strings.Join(r.env, " "); got != "CAUSAL_OUT=/tmp/x.jsonl CAUSAL_REPS=2 CAUSAL_SPEEDUPS=10,25" {
		t.Fatalf("entorno %q", got)
	}
	r.err = errors.New("falló")
	if _, _, err := RunPackage(r, store, "x", "./p", "", Options{}); err == nil {
		t.Fatal("el error de go test se propaga")
	}
}
