// Package ports define lo que la aplicación necesita: el reloj, el código instrumentado y dónde guardar.
package ports

import (
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
)

// Clock da la hora y duerme. El real usa time; los tests pueden usar uno falso.
type Clock interface {
	Now() time.Time
	Sleep(d time.Duration)
}

// Instrument es el código instrumentado con regiones y progreso: se le arma un experimento, se corre la
// carga y se leen los totales.
type Instrument interface {
	// Start prepara un experimento que acelera virtualmente region un speedup (0: línea de base).
	Start(region string, speedup float64)
	// Stop cierra el experimento y devuelve tiempo real, demora insertada y unidades de progreso.
	Stop() (wall, delay time.Duration, progress int)
	// Regions son las regiones vistas hasta ahora, ordenadas.
	Regions() []string
}

// Record es lo que se guarda de un test perfilado.
type Record struct {
	Test string       `json:"test"`
	Runs []causal.Run `json:"runs"`
}

// Store guarda y lee registros.
type Store interface {
	Append(r Record) error
	Load() ([]Record, error)
}

// TestRunner corre go test sobre un paquete con variables de entorno extra.
type TestRunner interface {
	Run(pkg, run string, env []string) (output string, err error)
}
