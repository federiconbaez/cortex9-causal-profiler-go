package causal

import (
	"sync"
	"testing"
	"time"
)

// fakeClock avanza solo cuando alguien duerme: los tests de contabilidad no dependen de la máquina.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(d time.Duration) { c.advance(d) }

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func withFakeClock(t *testing.T) *fakeClock {
	t.Helper()
	running.Lock()
	c := &fakeClock{now: time.Unix(0, 0)}
	prev := inst.clock
	inst.clock = c
	t.Cleanup(func() {
		inst.clock = prev
		running.Unlock()
	})
	return c
}

func TestDisabledInstrumentationIsANoop(t *testing.T) {
	end := Region("x")
	end()
	Progress("p")
	var wg WaitGroup
	wg.Go(func() {})
	wg.Wait()
	var m Mutex
	guarded := 0
	m.Lock()
	guarded++
	m.Unlock()
	c := NewChan[int](1)
	c.Send(1)
	c.Close()
	n := 0
	for v := range c.All() {
		n += v
	}
	if n != 1 || guarded != 1 {
		t.Fatal("el canal y el mutex deben funcionar como los de la biblioteca estándar")
	}
}

func TestRegionDelaysOthersAndWaiterInherits(t *testing.T) {
	clk := withFakeClock(t)
	inst.Start("hot", 0.5)
	var wg WaitGroup
	var other time.Duration
	wg.Go(func() {
		end := Region("hot")
		clk.advance(10 * time.Millisecond)
		end()
	})
	wg.Wait() // espera a que termine "hot": hereda su sello y no debe nada
	start := clk.Now()
	Progress("p")
	if paid := clk.Now().Sub(start); paid != 0 {
		t.Fatalf("quien esperaba pagó %v", paid)
	}
	done := make(chan struct{})
	go func() { // una goroutine que no heredó: debe la acumulación de la región
		defer close(done)
		s := clk.Now()
		Region("cold")()
		other = clk.Now().Sub(s)
	}()
	<-done
	wall, delay, progress := inst.Stop()
	if delay != 5*time.Millisecond || progress != 1 || wall != 10*time.Millisecond {
		t.Fatalf("totales %v %v %d", wall, delay, progress)
	}
	if other != 0 {
		t.Fatalf("una goroutine nueva no debe demoras anteriores, pagó %v", other)
	}
	if got := inst.Regions(); len(got) < 2 || got[0] != "cold" || got[1] != "hot" {
		t.Fatalf("regiones %v", got)
	}
}

func TestMutexAndChanPassStamps(t *testing.T) {
	clk := withFakeClock(t)
	inst.Start("hot", 1)
	var m Mutex
	ch := NewChan[int](1)
	var wg WaitGroup
	m.Lock()
	wg.Go(func() {
		end := Region("hot")
		clk.advance(4 * time.Millisecond)
		end()
		ch.Send(1)
	})
	wg.Wait()
	m.Unlock()
	start := clk.Now()
	if v, ok := ch.Recv(); !ok || v != 1 {
		t.Fatal("recv")
	}
	m.Lock()
	v := 2
	m.Unlock()
	Progress("p")
	if paid := clk.Now().Sub(start); paid != 0 {
		t.Fatalf("quien recibe hereda el sello del que envió: pagó %v (%d)", paid, v)
	}
	inst.Stop()
}

func TestOptionsFromEnv(t *testing.T) {
	t.Setenv("CAUSAL_REPS", "5")
	t.Setenv("CAUSAL_SPEEDUPS", "0, 10,25")
	o, err := optionsFromEnv()
	if err != nil || o.Reps != 5 || len(o.Speedups) != 2 || o.Speedups[1] != 0.25 {
		t.Fatalf("%+v %v", o, err)
	}
	t.Setenv("CAUSAL_REPS", "x")
	if _, err := optionsFromEnv(); err == nil {
		t.Fatal("reps inválido")
	}
	t.Setenv("CAUSAL_REPS", "")
	t.Setenv("CAUSAL_SPEEDUPS", "a")
	if _, err := optionsFromEnv(); err == nil {
		t.Fatal("speedups inválido")
	}
}

func TestProfileSkipsOutsideCausalprof(t *testing.T) {
	t.Setenv("CAUSAL_OUT", "")
	ran := false
	t.Run("skip", func(t *testing.T) {
		Profile(t, func() { ran = true })
	})
	if ran {
		t.Fatal("sin CAUSAL_OUT no corre la carga")
	}
}
