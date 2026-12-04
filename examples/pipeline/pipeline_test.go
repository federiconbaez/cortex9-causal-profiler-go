package pipeline

import (
	"testing"
	"time"

	"github.com/federiconbaez/cortex9-causal-profiler-go/causal"
)

var cfg = Config{Items: 25, Decode: 8 * time.Millisecond, Score: 16 * time.Millisecond, Write: 5 * time.Millisecond}

func TestProcessesAllItems(t *testing.T) {
	Run(Config{Items: 5})
}

func TestCausalPipeline(t *testing.T) { causal.Profile(t, func() { Run(cfg) }) }
