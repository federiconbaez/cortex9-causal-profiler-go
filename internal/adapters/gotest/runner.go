// Package gotest implementa ports.TestRunner con go test.
package gotest

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

// Runner corre go test en el directorio actual.
type Runner struct{}

var _ ports.TestRunner = Runner{}

// Run corre go test -count=1 -p 1 -v -run run pkg (un paquete por vez: los experimentos miden tiempos);
// un error incluye la salida para diagnosticar.
func (Runner) Run(pkg, run string, env []string) (string, error) {
	if run == "" {
		run = "."
	}
	cmd := exec.Command("go", "test", "-count=1", "-p", "1", "-v", "-timeout", "30m", "-run", run, pkg)
	cmd.Env = append(os.Environ(), env...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		return buf.String(), fmt.Errorf("go test %s: %w", pkg, err)
	}
	return buf.String(), nil
}
