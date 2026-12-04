// Package pipeline procesa ítems en tres etapas conectadas por canales: decode → score → write.
// El throughput lo fija la etapa más lenta.
package pipeline

import (
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/causal"
)

// Config son las duraciones de cada etapa por ítem.
type Config struct {
	Items                int
	Decode, Score, Write time.Duration
}

func stage(name string, d time.Duration) {
	defer causal.Region(name)()
	time.Sleep(d)
}

// Run procesa Items ítems.
func Run(c Config) {
	decoded, scored := causal.NewChan[int](1), causal.NewChan[int](1)
	var wg causal.WaitGroup
	wg.Go(func() {
		for i := range c.Items {
			stage("decode", c.Decode)
			decoded.Send(i)
		}
		decoded.Close()
	})
	wg.Go(func() {
		for v := range decoded.All() {
			stage("score", c.Score)
			scored.Send(v)
		}
		scored.Close()
	})
	for range scored.All() {
		stage("write", c.Write)
		causal.Progress("item")
	}
	wg.Wait()
}
