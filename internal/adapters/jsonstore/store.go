// Package jsonstore guarda registros como JSON por línea: varios tests pueden agregar al mismo archivo.
package jsonstore

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/ports"
)

// File es un ports.Store sobre un archivo.
type File struct{ Path string }

var _ ports.Store = File{}

// Append agrega un registro.
func (f File) Append(r ports.Record) error {
	fh, err := os.OpenFile(f.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		_ = fh.Close()
		return err
	}
	if _, err := fh.Write(append(data, '\n')); err != nil {
		_ = fh.Close()
		return err
	}
	return fh.Close()
}

// Load lee todos los registros.
func (f File) Load() ([]ports.Record, error) {
	fh, err := os.Open(f.Path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = fh.Close() }()
	var out []ports.Record
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for n := 1; sc.Scan(); n++ {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var r ports.Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", f.Path, n, err)
		}
		out = append(out, r)
	}
	return out, sc.Err()
}
