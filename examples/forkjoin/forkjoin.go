// Package forkjoin es una página que se arma con dos tareas en paralelo: render y fetch. Solo la más larga
// está en el camino crítico, y cuando se acorta lo suficiente, la otra pasa a serlo.
package forkjoin

import (
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/causal"
)

// Config son las duraciones de cada tarea (simuladas con sleeps para que el resultado no dependa de la CPU).
type Config struct {
	Pages         int
	Render, Fetch time.Duration
}

// Run arma Pages páginas.
func Run(c Config) {
	for range c.Pages {
		var wg causal.WaitGroup
		wg.Go(func() {
			defer causal.Region("render")()
			time.Sleep(c.Render)
		})
		wg.Go(func() {
			defer causal.Region("fetch")()
			time.Sleep(c.Fetch)
		})
		wg.Wait()
		causal.Progress("page")
	}
}
