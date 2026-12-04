package causal

import (
	"math"
	"sort"
	"testing"
	"time"
)

const ms = time.Millisecond

const tick = 10 * time.Microsecond

// simForkJoin simula, con pasos de 10 µs, iters iteraciones de un fork-join: main despierta a las tareas,
// cada una paga lo que debe, corre dentro de su región, paga al salir y despierta a main, que paga y marca
// progreso. Pagar es dormir lo que se debe y volver a mirar, como el adaptador real.
func simForkJoin(l *Ledger, iters int, tasks map[string]time.Duration, inherit bool) Run {
	main := l.Join(0)
	names := make([]string, 0, len(tasks))
	locals := map[string]*Local{}
	for name := range tasks {
		names = append(names, name)
		locals[name] = l.Join(0)
	}
	sort.Strings(names)
	type state struct {
		phase int // 0 paga antes de entrar, 1 corre en la región, 2 paga al salir, 3 terminó
		until time.Duration
	}
	now := time.Duration(0)
	pay := func(g *Local, st *state, next int) {
		if d := l.Owe(g, now); d >= tick {
			st.until = now + d
			return
		}
		st.phase = next
	}
	for range iters {
		states := map[string]*state{}
		for _, name := range names {
			if inherit {
				l.Inherit(locals[name], l.Signal(main))
			}
			states[name] = &state{until: now}
		}
		for done := 0; done < len(names); now += tick {
			for _, name := range names {
				st, g := states[name], locals[name]
				if st.phase == 3 || now < st.until {
					continue
				}
				switch st.phase {
				case 0:
					if pay(g, st, 1); st.phase == 1 {
						l.Enter(g, name, now)
						st.until = now + tasks[name]
					}
				case 1:
					l.Exit(g, name, now)
					st.phase = 2
					fallthrough
				case 2:
					if pay(g, st, 3); st.phase == 3 {
						done++
						if inherit {
							l.Inherit(main, l.Signal(g))
						}
					}
				}
			}
		}
		for st := (&state{until: now}); st.phase == 0; now += tick {
			if now >= st.until {
				pay(main, st, 1)
			}
		}
	}
	return Run{Region: l.Target, Speedup: l.Speedup, Wall: now, Delay: l.Global(now), Progress: iters}
}

func TestVirtualSpeedupMatchesRealSpeedupOnForkJoin(t *testing.T) {
	tasks := map[string]time.Duration{"a": 10 * ms, "b": 6 * ms}
	base := simForkJoin(NewLedger("", 0), 50, tasks, true)
	cases := []struct {
		region  string
		speedup float64
		real    map[string]time.Duration // la misma carga con la región de verdad más rápida
	}{
		{"a", 0.2, map[string]time.Duration{"a": 8 * ms, "b": 6 * ms}},
		{"a", 0.5, map[string]time.Duration{"a": 5 * ms, "b": 6 * ms}},
		{"b", 0.3, map[string]time.Duration{"a": 10 * ms, "b": 4200 * time.Microsecond}},
	}
	for _, c := range cases {
		virtual := simForkJoin(NewLedger(c.region, c.speedup), 50, tasks, true)
		real := simForkJoin(NewLedger("", 0), 50, c.real, true)
		curves, err := Analyze([]Run{base, virtual})
		if err != nil {
			t.Fatal(err)
		}
		pred := curves[0].Predict(c.speedup)
		gain := 1 - float64(real.Wall)/float64(base.Wall)
		if math.Abs(pred-gain) > 0.01 {
			t.Errorf("%s +%.0f%%: predicho %.4f, real %.4f", c.region, c.speedup*100, pred, gain)
		}
	}
}

func TestWithoutInheritanceTheWaiterPaysAndTheEstimateIsWrong(t *testing.T) {
	tasks := map[string]time.Duration{"a": 10 * ms, "b": 6 * ms}
	base := simForkJoin(NewLedger("", 0), 20, tasks, false)
	virtual := simForkJoin(NewLedger("a", 0.2), 20, tasks, false)
	curves, _ := Analyze([]Run{base, virtual})
	if g := curves[0].Predict(0.2); math.Abs(g) > 0.01 {
		t.Fatalf("sin herencia, la goroutine que espera paga la demora y anula la ganancia: esperaba 0, obtuve %.3f", g)
	}
}

func TestLedgerAccruesContinuouslyAndCredits(t *testing.T) {
	l := NewLedger("hot", 0.25)
	a, b := l.Join(0), l.Join(0)
	l.Enter(a, "cold", 0)
	l.Exit(a, "cold", 8*ms)
	if l.Global(8*ms) != 0 || l.Owe(b, 8*ms) != 0 {
		t.Fatal("una región no acelerada no inserta demoras")
	}
	l.Enter(a, "hot", 8*ms)
	l.Enter(a, "hot", 9*ms) // anidada: cuenta una vez
	if l.Owe(b, 12*ms) != ms || l.Owe(a, 12*ms) != 0 {
		t.Fatal("mientras a está en la región, b debe la acumulación y a no debe la suya")
	}
	l.Exit(a, "hot", 14*ms)
	if l.Global(20*ms) != 3*ms {
		t.Fatal("la salida anidada no cierra el intervalo")
	}
	l.Exit(a, "hot", 16*ms)
	if l.Global(30*ms) != 2*ms || l.Owe(a, 30*ms) != 0 || l.Owe(b, 30*ms) != ms || l.Owe(b, 30*ms) != 0 {
		t.Fatal("al salir se acredita lo propio; las demás deben el resto una sola vez")
	}
	if late := l.Join(40 * ms); l.Owe(late, 40*ms) != 0 {
		t.Fatal("una goroutine nueva no debe demoras anteriores")
	}
	c := &Local{}
	l.Inherit(c, l.Signal(a))
	if l.Owe(c, 40*ms) != 0 {
		t.Fatal("quien se despierta con el sello del que pagó no debe nada")
	}
	l.Inherit(c, Stamp(0))
	if c.Paid != l.Global(40*ms) {
		t.Fatal("un sello viejo no retrocede el contador")
	}
	off := NewLedger("hot", 0)
	g := off.Join(0)
	off.Enter(g, "hot", 0)
	off.Exit(g, "hot", ms)
	if off.Global(ms) != 0 {
		t.Fatal("speedup 0 es la línea de base")
	}
}

func TestAnalyzeRanksMediansAndInterpolates(t *testing.T) {
	r := func(region string, s float64, wall, delay int) Run {
		return Run{Region: region, Speedup: s, Wall: time.Duration(wall) * ms, Delay: time.Duration(delay) * ms, Progress: 10}
	}
	runs := []Run{
		r("", 0, 100, 0), r("", 0, 104, 0), r("", 0, 99, 0),
		r("crit", 0.1, 110, 20), r("crit", 0.1, 130, 20), r("crit", 0.1, 111, 20), // efectivos 90, 110, 91 → mediana 91
		r("crit", 0.2, 120, 40),
		r("side", 0.1, 120, 20), r("side", 0.2, 140, 40),
	}
	curves, err := Analyze(runs)
	if err != nil {
		t.Fatal(err)
	}
	if curves[0].Region != "crit" || curves[1].Region != "side" {
		t.Fatalf("ranking: %+v", curves)
	}
	if g := curves[0].Points[1].Gain; math.Abs(g-0.09) > 1e-9 {
		t.Fatalf("mediana: ganancia %.4f, esperaba 0.09", g)
	}
	if curves[1].Slope != 0 || curves[1].Predict(0.15) != 0 {
		t.Fatalf("región fuera del camino crítico: %+v", curves[1])
	}
	if p := curves[0].Predict(0.15); math.Abs(p-0.145) > 1e-9 {
		t.Fatalf("interpolación %.4f", p)
	}
	if curves[0].Predict(0.9) != curves[0].Points[2].Gain || curves[0].Predict(-1) != 0 {
		t.Fatal("fuera de rango devuelve el extremo")
	}
	if _, err := Analyze([]Run{r("x", 0.1, 10, 0)}); err == nil {
		t.Fatal("sin línea de base debe fallar")
	}
	if _, err := Analyze([]Run{{Wall: ms}}); err == nil {
		t.Fatal("sin progreso debe fallar")
	}
}

func TestWithinTolerance(t *testing.T) {
	cases := []struct {
		pred, real float64
		ok         bool
	}{{0.20, 0.19, true}, {0.20, 0.25, false}, {0.02, 0.0, true}, {0.05, 0.0, false}, {0.34, 0.40, true}}
	for _, c := range cases {
		if Within(c.pred, c.real) != c.ok {
			t.Errorf("Within(%.2f, %.2f) != %v", c.pred, c.real, c.ok)
		}
	}
}
