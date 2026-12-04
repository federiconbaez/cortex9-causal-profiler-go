// Command causalprof corre los experimentos de profiling causal de un paquete y muestra qué región conviene
// optimizar: cuánto mejora el programa entero si esa región fuera un X % más rápida.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/adapters/gotest"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/adapters/jsonstore"
	"github.com/federiconbaez/cortex9-causal-profiler-go/internal/app"
)

const usage = `uso:
  causalprof run [-speedups 10,20,30,40,50] [-reps 3] [-run REGEX] [-o FILE] [-json] PKG
  causalprof report [-json] FILE

códigos de salida: 0 ok, 1 ningún test llamó a causal.Profile, 2 error
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "report":
		return cmdReport(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "causalprof: subcomando desconocido %q\n%s", args[0], usage)
	return 2
}

func parseSpeedups(s string) ([]float64, error) {
	var out []float64
	for _, f := range strings.Split(s, ",") {
		p, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
		if err != nil || p <= 0 || p >= 100 {
			return nil, fmt.Errorf("aceleración inválida %q: tiene que estar entre 0 y 100 (exclusivo)", f)
		}
		out = append(out, p/100)
	}
	return out, nil
}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	speedups := fs.String("speedups", "10,20,30,40,50", "aceleraciones virtuales en %")
	reps := fs.Int("reps", 3, "repeticiones por experimento")
	runRe := fs.String("run", "", "regex de tests")
	out := fs.String("o", "", "archivo de resultados (por defecto, uno temporal)")
	asJSON := fs.Bool("json", false, "salida JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	sp, err := parseSpeedups(*speedups)
	if err != nil || fs.NArg() != 1 || *reps < 1 {
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "causalprof:", err)
		}
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	path := *out
	if path == "" {
		dir, err := os.MkdirTemp("", "causalprof-")
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "causalprof:", err)
			return 2
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path = filepath.Join(dir, "runs.jsonl")
	} else if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		_, _ = fmt.Fprintln(stderr, "causalprof:", err)
		return 2
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	store := jsonstore.File{Path: path}
	reports, output, err := app.RunPackage(gotest.Runner{}, store, path, fs.Arg(0), *runRe, app.Options{Speedups: sp, Reps: *reps})
	if errors.Is(err, os.ErrNotExist) {
		reports, err = nil, nil
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "causalprof: %v\n%s", err, output)
		return 2
	}
	return emit(reports, *asJSON, stdout, stderr)
}

func cmdReport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "salida JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	reports, err := app.Report(jsonstore.File{Path: fs.Arg(0)})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "causalprof:", err)
		return 2
	}
	return emit(reports, *asJSON, stdout, stderr)
}

func emit(reports []app.TestReport, asJSON bool, stdout, stderr io.Writer) int {
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if reports == nil {
			reports = []app.TestReport{}
		}
		_ = enc.Encode(reports)
	} else {
		printText(stdout, reports)
	}
	if len(reports) == 0 {
		_, _ = fmt.Fprintln(stderr, "causalprof: ningún test llamó a causal.Profile")
		return 1
	}
	return 0
}

func printText(w io.Writer, reports []app.TestReport) {
	for _, r := range reports {
		_, _ = fmt.Fprintf(w, "%s\n", r.Test)
		if len(r.Curves) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(w, "  %-16s %9s", "región", "pendiente")
		for _, p := range r.Curves[0].Points[1:] {
			_, _ = fmt.Fprintf(w, " %7s", fmt.Sprintf("+%.0f%%", p.Speedup*100))
		}
		_, _ = fmt.Fprintln(w)
		for _, c := range r.Curves {
			_, _ = fmt.Fprintf(w, "  %-16s %9.2f", c.Region, c.Slope)
			for _, p := range c.Points[1:] {
				_, _ = fmt.Fprintf(w, " %6.1f%%", p.Gain*100)
			}
			_, _ = fmt.Fprintln(w)
		}
		best := r.Curves[0]
		if best.Slope < 0.05 {
			_, _ = fmt.Fprintln(w, "  ninguna región está en el camino crítico: acelerarlas no mejora el progreso")
		} else {
			_, _ = fmt.Fprintf(w, "  optimizá primero %s: cada 10 %% más rápida ≈ %.1f %% más progreso\n", best.Region, best.Slope*10)
		}
	}
}
