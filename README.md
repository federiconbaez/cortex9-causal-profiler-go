# causalprof — profiling causal para Go

pprof te dice dónde se gasta el tiempo. No te dice **qué conviene optimizar**: en un programa concurrente, acelerar
la función más caliente puede no mejorar nada porque no está en el camino crítico, y acelerar otra un 20 % puede
dar un 20 %. `causalprof` lo mide: para cada región marcada, cuánto mejoraría el programa entero si esa región
fuera un 10 %, 20 %, … 50 % más rápida, **sin tener que optimizarla primero**.

```
$ causalprof run ./examples/...
TestCausalForkJoin
  región           pendiente    +10%    +20%    +30%    +40%    +50%
  render                1.00   10.2%   20.0%   29.7%   39.4%   39.9%
  fetch                -0.01   -0.3%   -0.1%    0.1%    0.0%   -0.2%
  optimizá primero render: cada 10 % más rápida ≈ 10.0 % más progreso
TestCausalPipeline
  región           pendiente    +10%    +20%    +30%    +40%    +50%
  score                 0.98    9.9%   19.5%   29.3%   39.1%   48.9%
  decode                0.03    0.4%    0.6%    1.1%    1.1%    1.0%
  write                 0.03    0.4%    0.4%    0.4%    0.9%    1.1%
  optimizá primero score: cada 10 % más rápida ≈ 9.8 % más progreso
```

Fijate en `render`: hasta +40 % la ganancia es lineal y después se aplana, porque `fetch` (12 ms contra 20 ms)
pasa a ser el camino crítico. Eso es lo que un perfil de CPU no puede mostrar.

## Instalación

```
go install github.com/federiconbaez/cortex9-causal-profiler-go/cmd/causalprof@latest
go get github.com/federiconbaez/cortex9-causal-profiler-go/causal
```

## Uso

1. Marcá regiones y progreso:

   ```go
   func handle(req Request) {
       defer causal.Region("parse")()
       ...
   }
   ...
   causal.Progress("request")
   ```

   Donde una goroutine despierta a otra, usá `causal.WaitGroup`, `causal.Mutex` o `causal.Chan[T]` (misma
   semántica que los de la biblioteca estándar). Fuera de un experimento, todo cuesta una lectura atómica.

2. Escribí un test que corra una carga representativa:

   ```go
   func TestCausal(t *testing.T) { causal.Profile(t, func() { runBatch(200) }) }
   ```

   En un `go test` normal se saltea.

3. Corré:

   ```
   causalprof run [-speedups 10,20,30,40,50] [-reps 3] [-run REGEX] [-o FILE] [-json] PKG
   causalprof report [-json] FILE
   ```

   `-o` guarda las corridas crudas (JSON por línea) para volver a analizarlas con `report`. `-json` devuelve
   `[{test, curves: [{region, slope, points: [{speedup, gain}]}]}]`, ordenado por pendiente.

Códigos de salida: **0** ok, **1** ningún test llamó a `causal.Profile`, **2** error de uso o de `go test`.

También podés usarlo como biblioteca: `causal.Experiment(workload, causal.Options{...})` devuelve las curvas.

## Cómo funciona

Es el método de *Coz* (Curtsinger y Berger, SOSP 2015) con regiones explícitas en vez de muestreo de líneas:

- **Aceleración virtual.** No se puede hacer más rápida una región, pero sí más lento todo lo demás. Mientras una
  goroutine está dentro de la región R, una demora global crece `s` por unidad de tiempo; todas las demás la deben
  y la pagan durmiendo en sus puntos de control (entrada y salida de regiones, progreso, `Done`, `Unlock`,
  `Send`), y vuelven a mirar porque mientras duermen se acumula más. La que ejecutó R se acredita lo suyo.
- **Herencia.** Una goroutine que estaba bloqueada no debe lo que se acumuló mientras esperaba: hereda el
  contador de quien la despertó. Sin esto, quien espera en un `Wait` pagaría la demora en el camino crítico y la
  predicción daría 0 (hay un test de dominio que lo muestra).
- **Tiempo efectivo** = tiempo real − demora insertada. La ganancia predicha es
  `1 − (efectivo_s / progreso_s) / (real_0 / progreso_0)`, con la mediana de las repeticiones, que se intercalan
  con la línea de base para repartir el ruido de la máquina.
- `time.Sleep` se pasa entre 0,3 y 1 ms; cada exceso al pagar caería en el camino crítico y sesgaría la
  predicción hacia abajo (lo medimos: 13 % predicho contra 20 % real). Por eso el reloj real duerme hasta 1,5 ms
  antes y termina con espera activa.

## Precisión (`make demo`, en cada CI)

Comparación de la ganancia **predicha** con la **real**, corriendo el mismo programa con la región efectivamente
más rápida (criterio: ±15 % relativo, o ±3 puntos si la ganancia real es ~0):

| ejemplo | región | aceleración | predicho | real |
|---|---|---|---|---|
| fork-join (render 20 ms ‖ fetch 12 ms) | render | 20 % | 19.7 % | 19.5 % |
| | render | 50 % | 40.3 % | 39.0 % |
| | fetch | 50 % | −0.3 % | −0.6 % |
| pipeline (decode 8 → score 16 → write 5 ms) | score | 30 % | 29.0 % | 28.9 % |
| | decode | 30 % | 0.6 % | 0.3 % |
| | write | 30 % | 0.5 % | −0.5 % |

Los ejemplos simulan el trabajo con `sleep` para que la medición no dependa de la CPU del runner de CI.

## Límites

- Las regiones son explícitas: medís lo que marcás. La granularidad útil es de cientos de microsegundos para
  arriba (identificar la goroutine cuesta ~1 µs por punto de control).
- La herencia solo viaja por `causal.WaitGroup`, `causal.Mutex` y `causal.Chan`. Si una goroutine se despierta
  por otro mecanismo (un canal común, `sync.Cond`), paga demoras de más y la región que la despertó parece menos
  importante de lo que es.
- Un experimento por vez por proceso (`causal.Profile` y `causal.Experiment` se serializan).

## Arquitectura

```
internal/domain/causal    contabilidad de demoras (créditos, deudas, herencia) y análisis (puro, la hora es un argumento)
internal/ports            Clock, Instrument, Store y TestRunner
internal/app              experimentos intercalados, perfil de un test y reporte
causal                    API pública: regiones, progreso, primitivas con herencia (implementa Instrument)
internal/adapters/...     realclock (sueño preciso), jsonstore, gotest
cmd/causalprof            CLI
```

`scripts/check-hexagonal.sh` verifica en CI que el dominio no importe E/S ni capas externas.

## Desarrollo

```
make lint   # gofmt, go vet, capas, golangci-lint
make test   # go test -race -short ./...
make demo   # curvas de los ejemplos y predicho vs real
```
