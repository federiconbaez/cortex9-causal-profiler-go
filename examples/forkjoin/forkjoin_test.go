package forkjoin

import (
	"testing"
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/causal"
)

func TestBuildsPages(t *testing.T) { Run(Config{Pages: 3}) }

func TestCausalForkJoin(t *testing.T) {
	causal.Profile(t, func() { Run(Config{Pages: 20, Render: 20 * time.Millisecond, Fetch: 12 * time.Millisecond}) })
}
