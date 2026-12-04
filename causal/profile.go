package causal

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/adapters/jsonstore"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/adapters/realclock"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/app"
	dom "github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
)

// Curve es la curva causal de una región: ganancia del programa según cuánto se acelere la región.
type Curve = dom.Curve

// Run es una corrida de un experimento.
type Run = dom.Run

// Options configura un experimento.
type Options = app.Options

var running sync.Mutex // un experimento por vez: el estado de las regiones es global

func init() { inst.clock = realclock.Clock{} }

// Experiment corre workload bajo la línea de base y cada aceleración virtual de cada región, y devuelve las
// curvas ordenadas por pendiente (las que más conviene optimizar primero) junto con las corridas.
func Experiment(workload func(), o Options) ([]Curve, []Run, error) {
	running.Lock()
	defer running.Unlock()
	runs, err := app.Experiment(inst, workload, o)
	if err != nil {
		return nil, nil, err
	}
	curves, err := dom.Analyze(runs)
	return curves, runs, err
}

func optionsFromEnv() (Options, error) {
	o := Options{Reps: 3}
	if v := os.Getenv("CAUSAL_REPS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return o, fmt.Errorf("CAUSAL_REPS inválido: %q", v)
		}
		o.Reps = n
	}
	if v := os.Getenv("CAUSAL_SPEEDUPS"); v != "" {
		for _, f := range strings.Split(v, ",") {
			p, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
			if err != nil {
				return o, fmt.Errorf("CAUSAL_SPEEDUPS inválido: %q", v)
			}
			if p != 0 {
				o.Speedups = append(o.Speedups, p/100)
			}
		}
	}
	return o, nil
}

// Profile perfila workload desde un test. Solo corre bajo `causalprof run`, que define CAUSAL_OUT; en un
// go test normal se saltea.
func Profile(t testing.TB, workload func()) {
	t.Helper()
	out := os.Getenv("CAUSAL_OUT")
	if out == "" {
		t.Skip("causal.Profile corre bajo causalprof run")
	}
	o, err := optionsFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	running.Lock()
	defer running.Unlock()
	curves, err := app.Profile(inst, jsonstore.File{Path: out}, t.Name(), workload, o)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range curves {
		t.Logf("%-20s pendiente %.2f", c.Region, c.Slope)
	}
}

// Within dice si una ganancia predicha coincide con la real: ±15 % relativo, o ±3 puntos si la real es ~0.
func Within(predicted, real float64) bool { return dom.Within(predicted, real) }

// Find devuelve la curva de region.
func Find(curves []Curve, region string) (Curve, bool) {
	for _, c := range curves {
		if c.Region == region {
			return c, true
		}
	}
	return Curve{}, false
}
