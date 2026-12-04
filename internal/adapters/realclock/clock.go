// Package realclock implementa ports.Clock con el paquete time.
package realclock

import (
	"runtime"
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

// Clock es el reloj del sistema.
type Clock struct{}

var _ ports.Clock = Clock{}

// spinWindow es cuánto antes del final deja de dormir y espera activamente: time.Sleep se pasa entre 0,3 y 1 ms,
// y cada exceso al pagar una demora se sumaría al camino crítico y sesgaría la predicción hacia abajo.
const spinWindow = 1500 * time.Microsecond

// Now devuelve la hora actual.
func (Clock) Now() time.Time { return time.Now() }

// Sleep duerme d con precisión de microsegundos.
func (Clock) Sleep(d time.Duration) {
	deadline := time.Now().Add(d)
	if d > spinWindow {
		time.Sleep(d - spinWindow)
	}
	for time.Now().Before(deadline) {
		runtime.Gosched()
	}
}
