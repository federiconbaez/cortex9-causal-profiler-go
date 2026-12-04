// Package app corre los experimentos de profiling causal y arma el reporte.
package app

import (
	"fmt"
	"strings"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

// Options configura los experimentos.
type Options struct {
	Speedups []float64 // aceleraciones virtuales a probar (sin el 0, que siempre se corre)
	Reps     int       // repeticiones de cada experimento
	Regions  []string  // vacío: todas las que aparezcan en la primera corrida
}

// DefaultSpeedups son 10 %, 20 %, …, 50 %.
var DefaultSpeedups = []float64{0.1, 0.2, 0.3, 0.4, 0.5}

func measure(inst ports.Instrument, workload func(), region string, speedup float64) causal.Run {
	inst.Start(region, speedup)
	workload()
	wall, delay, progress := inst.Stop()
	return causal.Run{Region: region, Speedup: speedup, Wall: wall, Delay: delay, Progress: progress}
}

// Experiment corre la línea de base y cada región × aceleración, intercalando las repeticiones para que el
// ruido de la máquina se reparta parejo.
func Experiment(inst ports.Instrument, workload func(), o Options) ([]causal.Run, error) {
	if o.Reps < 1 {
		o.Reps = 1
	}
	if len(o.Speedups) == 0 {
		o.Speedups = DefaultSpeedups
	}
	for _, s := range o.Speedups {
		if s <= 0 || s >= 1 {
			return nil, fmt.Errorf("aceleración %.2f fuera de (0, 1)", s)
		}
	}
	measure(inst, workload, "", 0) // calentamiento: descubre regiones y llena cachés
	regions := o.Regions
	if len(regions) == 0 {
		regions = inst.Regions()
	}
	if len(regions) == 0 {
		return nil, fmt.Errorf("la carga no pasó por ninguna causal.Region")
	}
	var runs []causal.Run
	for range o.Reps {
		base := measure(inst, workload, "", 0)
		if base.Progress == 0 {
			return nil, fmt.Errorf("la carga no marcó progreso (causal.Progress)")
		}
		runs = append(runs, base)
		for _, r := range regions {
			for _, s := range o.Speedups {
				runs = append(runs, measure(inst, workload, r, s))
			}
		}
	}
	return runs, nil
}

// Profile corre el experimento y guarda el registro del test.
func Profile(inst ports.Instrument, store ports.Store, test string, workload func(), o Options) ([]causal.Curve, error) {
	runs, err := Experiment(inst, workload, o)
	if err != nil {
		return nil, err
	}
	if err := store.Append(ports.Record{Test: test, Runs: runs}); err != nil {
		return nil, err
	}
	return causal.Analyze(runs)
}

// TestReport es el análisis de un test perfilado.
type TestReport struct {
	Test   string         `json:"test"`
	Curves []causal.Curve `json:"curves"`
}

// Report analiza todo lo guardado.
func Report(store ports.Store) ([]TestReport, error) {
	recs, err := store.Load()
	if err != nil {
		return nil, err
	}
	var out []TestReport
	for _, r := range recs {
		curves, err := causal.Analyze(r.Runs)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.Test, err)
		}
		out = append(out, TestReport{Test: r.Test, Curves: curves})
	}
	return out, nil
}

// RunPackage corre los tests de pkg que llaman a causal.Profile y analiza lo que guardaron en store, cuya
// ruta recibe el test por CAUSAL_OUT.
func RunPackage(r ports.TestRunner, store ports.Store, outPath, pkg, run string, o Options) ([]TestReport, string, error) {
	env := []string{"CAUSAL_OUT=" + outPath, fmt.Sprintf("CAUSAL_REPS=%d", o.Reps)}
	if len(o.Speedups) > 0 {
		var parts []string
		for _, s := range o.Speedups {
			parts = append(parts, fmt.Sprintf("%g", s*100))
		}
		env = append(env, "CAUSAL_SPEEDUPS="+strings.Join(parts, ","))
	}
	out, err := r.Run(pkg, run, env)
	if err != nil {
		return nil, out, err
	}
	reps, err := Report(store)
	return reps, out, err
}
