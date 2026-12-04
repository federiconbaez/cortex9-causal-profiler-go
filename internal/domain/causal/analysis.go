package causal

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Run es una repetición de un experimento: una corrida completa de la carga.
type Run struct {
	Region   string        `json:"region"` // "" en la línea de base
	Speedup  float64       `json:"speedup"`
	Wall     time.Duration `json:"wall_ns"`
	Delay    time.Duration `json:"delay_ns"`
	Progress int           `json:"progress"`
}

// Effective es el período efectivo por unidad de progreso.
func (r Run) Effective() (float64, error) {
	if r.Progress <= 0 {
		return 0, fmt.Errorf("corrida sin progreso (region %q, speedup %.2f)", r.Region, r.Speedup)
	}
	return float64(r.Wall-r.Delay) / float64(r.Progress), nil
}

// Point es la ganancia predicha del programa al acelerar la región Speedup.
type Point struct {
	Speedup float64 `json:"speedup"`
	Gain    float64 `json:"gain"`
}

// Curve es la curva causal de una región.
type Curve struct {
	Region string  `json:"region"`
	Points []Point `json:"points"`
	// Slope es la ganancia por unidad de aceleración en el tramo inicial (≈1: camino crítico; ≈0: no importa).
	Slope float64 `json:"slope"`
}

func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

type key struct {
	region  string
	speedup float64
}

// Analyze arma las curvas: mediana de repeticiones, ganancia relativa a la línea de base, y ranking por
// pendiente (desempate por ganancia máxima).
func Analyze(runs []Run) ([]Curve, error) {
	byKey := map[key][]float64{}
	var base []float64
	for _, r := range runs {
		e, err := r.Effective()
		if err != nil {
			return nil, err
		}
		if r.Region == "" || r.Speedup == 0 {
			base = append(base, e)
			continue
		}
		k := key{r.Region, r.Speedup}
		byKey[k] = append(byKey[k], e)
	}
	if len(base) == 0 {
		return nil, fmt.Errorf("no hay corridas de línea de base (speedup 0)")
	}
	b := median(base)
	curves := map[string]*Curve{}
	for k, es := range byKey {
		c := curves[k.region]
		if c == nil {
			c = &Curve{Region: k.region, Points: []Point{{0, 0}}}
			curves[k.region] = c
		}
		c.Points = append(c.Points, Point{k.speedup, 1 - median(es)/b})
	}
	var out []Curve
	for _, c := range curves {
		sort.Slice(c.Points, func(i, j int) bool { return c.Points[i].Speedup < c.Points[j].Speedup })
		c.Slope = initialSlope(c.Points)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if math.Abs(out[i].Slope-out[j].Slope) > 1e-9 {
			return out[i].Slope > out[j].Slope
		}
		return out[i].Region < out[j].Region
	})
	return out, nil
}

// initialSlope ajusta por mínimos cuadrados, por el origen, los puntos con speedup ≤ 0.2 (o los dos primeros
// no nulos si no hay): la pendiente local es la que importa para decidir qué optimizar primero.
func initialSlope(ps []Point) float64 {
	var num, den float64
	used := 0
	for _, p := range ps {
		if p.Speedup == 0 {
			continue
		}
		if p.Speedup > 0.2 && used >= 2 {
			break
		}
		num += p.Speedup * p.Gain
		den += p.Speedup * p.Speedup
		used++
	}
	if den == 0 {
		return 0
	}
	return num / den
}

// Predict interpola linealmente la ganancia de la curva en speedup s (fuera de rango, el extremo más cercano).
func (c Curve) Predict(s float64) float64 {
	ps := c.Points
	if len(ps) == 0 {
		return 0
	}
	if s <= ps[0].Speedup {
		return ps[0].Gain
	}
	for i := 1; i < len(ps); i++ {
		if s <= ps[i].Speedup {
			a, b := ps[i-1], ps[i]
			return a.Gain + (b.Gain-a.Gain)*(s-a.Speedup)/(b.Speedup-a.Speedup)
		}
	}
	return ps[len(ps)-1].Gain
}

// Within dice si una predicción coincide con la ganancia real: ±15 % relativo, o ±3 puntos si la real es ~0.
func Within(predicted, real float64) bool {
	if math.Abs(real) < 0.05 {
		return math.Abs(predicted-real) <= 0.03
	}
	return math.Abs(predicted-real) <= 0.15*math.Abs(real)
}
