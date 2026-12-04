package causal

import (
	"iter"
	"sync"

	dom "github.com/federiconbaez/cortex9-causal-profiler-go/internal/domain/causal"
)

func maxStamp(a, b dom.Stamp) dom.Stamp {
	if b > a {
		return b
	}
	return a
}

// WaitGroup es un sync.WaitGroup que pasa el sello de quien termina a quien espera.
type WaitGroup struct {
	wg    sync.WaitGroup
	mu    sync.Mutex
	stamp dom.Stamp
}

// Add suma delta.
func (w *WaitGroup) Add(delta int) { w.wg.Add(delta) }

// Done marca una tarea terminada.
func (w *WaitGroup) Done() {
	s := signal()
	w.mu.Lock()
	w.stamp = maxStamp(w.stamp, s)
	w.mu.Unlock()
	w.wg.Done()
}

// Go corre f en una goroutine contada por el grupo.
func (w *WaitGroup) Go(f func()) {
	w.wg.Add(1)
	s := signal()
	go func() {
		defer w.Done()
		inherit(s)
		f()
	}()
}

// Wait espera a que terminen todas y hereda el sello del último.
func (w *WaitGroup) Wait() {
	w.wg.Wait()
	w.mu.Lock()
	s := w.stamp
	w.mu.Unlock()
	inherit(s)
}

// Mutex es un sync.Mutex que pasa el sello de quien libera a quien toma.
type Mutex struct {
	m     sync.Mutex
	stamp dom.Stamp
}

// Lock toma el mutex.
func (m *Mutex) Lock() {
	m.m.Lock()
	inherit(m.stamp)
}

// Unlock libera el mutex.
func (m *Mutex) Unlock() {
	m.stamp = signal()
	m.m.Unlock()
}

type item[T any] struct {
	v T
	s dom.Stamp
}

// Chan es un canal que lleva el sello de quien envía a quien recibe.
type Chan[T any] struct{ c chan item[T] }

// NewChan crea un canal con buffer n.
func NewChan[T any](n int) *Chan[T] { return &Chan[T]{c: make(chan item[T], n)} }

// Send envía v.
func (c *Chan[T]) Send(v T) { c.c <- item[T]{v, signal()} }

// Recv recibe; ok es false si el canal está cerrado y vacío.
func (c *Chan[T]) Recv() (T, bool) {
	it, ok := <-c.c
	if ok {
		inherit(it.s)
	}
	return it.v, ok
}

// Close cierra el canal.
func (c *Chan[T]) Close() { close(c.c) }

// All recorre lo recibido hasta que se cierre el canal.
func (c *Chan[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for {
			v, ok := c.Recv()
			if !ok || !yield(v) {
				return
			}
		}
	}
}
