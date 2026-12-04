// Package acceptance compara, sobre los ejemplos, la ganancia predicha por aceleración virtual con la ganancia
// real de correr el mismo programa con la región de verdad más rápida.
package acceptance

import (
	"sort"
	"testing"
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/causal"
	"github.com/federiconbaez/cortex9-causal-profiler-go/examples/forkjoin"
	"github.com/federiconbaez/cortex9-causal-profiler-go/examples/pipeline"
)

type check struct {
	region  string
	speedup float64
	faster  func() // la carga con la región acelerada de verdad
}

func wall(f func(), reps int) time.Duration {
	var ts []time.Duration
	for range reps {
		start := time.Now()
		f()
		ts = append(ts, time.Since(start))
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i] < ts[j] })
	return ts[len(ts)/2]
}

func verify(t *testing.T, base func(), checks []check) {
	t.Helper()
	speedups := map[float64]bool{}
	for _, c := range checks {
		speedups[c.speedup] = true
	}
	var o causal.Options
	for s := range speedups {
		o.Speedups = append(o.Speedups, s)
	}
	sort.Float64s(o.Speedups)
	o.Reps = 3
	curves, _, err := causal.Experiment(base, o)
	if err != nil {
		t.Fatal(err)
	}
	b := wall(base, 3)
	for _, c := range checks {
		curve, ok := causal.Find(curves, c.region)
		if !ok {
			t.Fatalf("no hay curva para %s", c.region)
		}
		pred := curve.Predict(c.speedup)
		real := 1 - float64(wall(c.faster, 3))/float64(b)
		t.Logf("%-7s +%2.0f%%: predicho %5.1f%%  real %5.1f%%", c.region, c.speedup*100, pred*100, real*100)
		if !causal.Within(pred, real) {
			t.Errorf("%s +%.0f%%: predicho %.3f fuera de la tolerancia de la ganancia real %.3f", c.region, c.speedup*100, pred, real)
		}
	}
}

func TestForkJoinPredictionsMatchRealGains(t *testing.T) {
	if testing.Short() {
		t.Skip("mide tiempos reales")
	}
	cfg := forkjoin.Config{Pages: 20, Render: 20 * time.Millisecond, Fetch: 12 * time.Millisecond}
	with := func(render, fetch time.Duration) func() {
		c := cfg
		c.Render, c.Fetch = render, fetch
		return func() { forkjoin.Run(c) }
	}
	verify(t, with(cfg.Render, cfg.Fetch), []check{
		{"render", 0.2, with(16*time.Millisecond, cfg.Fetch)},
		{"render", 0.5, with(10*time.Millisecond, cfg.Fetch)}, // fetch pasa a ser el camino crítico: 40 %, no 50 %
		{"fetch", 0.5, with(cfg.Render, 6*time.Millisecond)},
	})
}

func TestPipelinePredictionsMatchRealGains(t *testing.T) {
	if testing.Short() {
		t.Skip("mide tiempos reales")
	}
	cfg := pipeline.Config{Items: 25, Decode: 8 * time.Millisecond, Score: 16 * time.Millisecond, Write: 5 * time.Millisecond}
	with := func(f func(*pipeline.Config)) func() {
		c := cfg
		f(&c)
		return func() { pipeline.Run(c) }
	}
	verify(t, with(func(*pipeline.Config) {}), []check{
		{"score", 0.3, with(func(c *pipeline.Config) { c.Score = 11200 * time.Microsecond })},
		{"decode", 0.3, with(func(c *pipeline.Config) { c.Decode = 5600 * time.Microsecond })},
		{"write", 0.3, with(func(c *pipeline.Config) { c.Write = 3500 * time.Microsecond })},
	})
}
