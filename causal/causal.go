// Package causal es la API para instrumentar un programa Go y perfilarlo causalmente.
//
// Marcá las regiones que querés evaluar y el progreso que te importa:
//
//	defer causal.Region("parse")()
//	causal.Progress("request")
//
// y donde una goroutine despierta a otra usá causal.WaitGroup, causal.Mutex o causal.Chan. Fuera de un
// experimento todo esto cuesta una lectura atómica.
package causal

import (
	"bytes"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	dom "github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

// minPay es la deuda por debajo de la cual no vale la pena dormir (la resolución de time.Sleep).
const minPay = 20 * time.Microsecond

type instrument struct {
	clock    ports.Clock
	mu       sync.Mutex
	ledger   *dom.Ledger
	epoch    time.Time
	locals   map[int64]*dom.Local
	regions  map[string]bool
	progress int
}

var (
	enabled atomic.Bool
	inst    = &instrument{regions: map[string]bool{}}
)

var _ ports.Instrument = inst

func goid() int64 {
	var buf [64]byte
	b := buf[:runtime.Stack(buf[:], false)]
	b = bytes.TrimPrefix(b, []byte("goroutine "))
	id, _ := strconv.ParseInt(string(b[:bytes.IndexByte(b, ' ')]), 10, 64)
	return id
}

// now debe llamarse con mu tomado.
func (in *instrument) now() time.Duration { return in.clock.Now().Sub(in.epoch) }

// local devuelve el estado de la goroutine actual; debe llamarse con mu tomado.
func (in *instrument) local() *dom.Local {
	id := goid()
	g := in.locals[id]
	if g == nil {
		g = in.ledger.Join(in.now())
		in.locals[id] = g
	}
	return g
}

// settle duerme lo que g debe hasta que la deuda sea despreciable.
func (in *instrument) settle(g *dom.Local) {
	for {
		in.mu.Lock()
		d := in.ledger.Owe(g, in.now())
		in.mu.Unlock()
		if d < minPay {
			return
		}
		in.clock.Sleep(d)
	}
}

func (in *instrument) current() *dom.Local {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.local()
}

// Start implementa ports.Instrument.
func (in *instrument) Start(region string, speedup float64) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.ledger = dom.NewLedger(region, speedup)
	in.locals = map[int64]*dom.Local{}
	in.progress = 0
	in.epoch = in.clock.Now()
	enabled.Store(true)
}

// Stop implementa ports.Instrument.
func (in *instrument) Stop() (time.Duration, time.Duration, int) {
	enabled.Store(false)
	in.mu.Lock()
	defer in.mu.Unlock()
	now := in.now()
	return now, in.ledger.Global(now), in.progress
}

// Regions implementa ports.Instrument.
func (in *instrument) Regions() []string {
	in.mu.Lock()
	defer in.mu.Unlock()
	var out []string
	for r := range in.regions {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

func noop() {}

// Region marca la entrada a una región; llamá a la función que devuelve al salir (típicamente con defer).
// Entrada y salida tienen que ocurrir en la misma goroutine.
func Region(name string) func() {
	if !enabled.Load() {
		return noop
	}
	g := inst.current()
	inst.settle(g)
	inst.mu.Lock()
	inst.regions[name] = true
	inst.ledger.Enter(g, name, inst.now())
	inst.mu.Unlock()
	return func() {
		inst.mu.Lock()
		inst.ledger.Exit(g, name, inst.now())
		inst.mu.Unlock()
		inst.settle(g)
	}
}

// Progress marca una unidad de trabajo terminada (una request, un ítem procesado).
func Progress(name string) {
	if !enabled.Load() {
		return
	}
	g := inst.current()
	inst.settle(g)
	inst.mu.Lock()
	inst.progress++
	inst.mu.Unlock()
}

// signal paga lo que debe la goroutine actual y devuelve su sello para quien vaya a despertar.
func signal() dom.Stamp {
	if !enabled.Load() {
		return 0
	}
	g := inst.current()
	inst.settle(g)
	inst.mu.Lock()
	defer inst.mu.Unlock()
	return inst.ledger.Signal(g)
}

// inherit aplica a la goroutine actual el sello de quien la despertó.
func inherit(s dom.Stamp) {
	if !enabled.Load() {
		return
	}
	inst.mu.Lock()
	defer inst.mu.Unlock()
	inst.ledger.Inherit(inst.local(), s)
}
