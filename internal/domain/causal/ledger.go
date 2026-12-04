// Package causal es el dominio del profiling causal: la contabilidad de demoras de la aceleración virtual
// y el análisis de los experimentos. Es puro: recibe la hora como argumento y no crea goroutines.
package causal

import "time"

// Local es el estado de una goroutine: cuánta demora global ya pagó (o se acreditó).
type Local struct {
	Paid  time.Duration
	start time.Duration // entrada a la región acelerada (válida si depth > 0)
	depth int
}

// Stamp es lo que una goroutine deja al despertar a otra: su contador pagado.
type Stamp time.Duration

// Ledger lleva la demora de un experimento que acelera virtualmente la región Target un Speedup (0..1).
//
// La demora se acumula de forma continua mientras alguna goroutine está dentro de Target (Speedup por cada
// unidad de tiempo, como el muestreo de Coz) y la debe todo el resto. Quien está en Target no debe su propia
// acumulación: al salir se la acredita.
type Ledger struct {
	Target  string
	Speedup float64
	done    time.Duration
	active  map[*Local]bool
}

// NewLedger crea la contabilidad de un experimento. Con speedup 0 no se inserta ninguna demora.
func NewLedger(target string, speedup float64) *Ledger {
	return &Ledger{Target: target, Speedup: speedup, active: map[*Local]bool{}}
}

func (l *Ledger) on(region string) bool { return l.Speedup > 0 && region == l.Target }

func (l *Ledger) scaled(d time.Duration) time.Duration { return time.Duration(float64(d) * l.Speedup) }

// Join registra una goroutine nueva en el instante now: no debe demoras anteriores a su existencia.
func (l *Ledger) Join(now time.Duration) *Local { return &Local{Paid: l.Global(now)} }

// Enter registra que g entra a region en now. Las entradas anidadas a la misma región cuentan una vez.
func (l *Ledger) Enter(g *Local, region string, now time.Duration) {
	if !l.on(region) {
		return
	}
	if g.depth == 0 {
		g.start = now
		l.active[g] = true
	}
	g.depth++
}

// Exit registra que g sale de region en now: su acumulación pasa a la demora global y se la acredita.
func (l *Ledger) Exit(g *Local, region string, now time.Duration) {
	if !l.on(region) || g.depth == 0 {
		return
	}
	g.depth--
	if g.depth > 0 {
		return
	}
	d := l.scaled(now - g.start)
	l.done += d
	g.Paid += d
	delete(l.active, g)
}

// Global es la demora total insertada hasta now; se resta del tiempo real para obtener el efectivo.
func (l *Ledger) Global(now time.Duration) time.Duration {
	g := l.done
	for x := range l.active {
		g += l.scaled(now - x.start)
	}
	return g
}

// Owe devuelve cuánto debe dormir g en now y lo da por pagado. Mientras duerme se puede acumular más:
// quien paga vuelve a llamar hasta que la deuda sea despreciable.
func (l *Ledger) Owe(g *Local, now time.Duration) time.Duration {
	d := l.Global(now) - g.Paid
	if g.depth > 0 {
		d -= l.scaled(now - g.start)
	}
	if d <= 0 {
		return 0
	}
	g.Paid += d
	return d
}

// Signal es el sello que deja g al despertar a otra goroutine (antes debe haber pagado lo que debía).
func (l *Ledger) Signal(g *Local) Stamp { return Stamp(g.Paid) }

// Inherit aplica a g el sello de quien la despertó: no paga lo que se acumuló mientras esperaba.
func (l *Ledger) Inherit(g *Local, s Stamp) {
	if time.Duration(s) > g.Paid {
		g.Paid = time.Duration(s)
	}
}
