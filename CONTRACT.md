# CONTRATO — cortex9-causal-profiler-go (`causalprof`)

## Dolor
pprof dice dónde se gasta el tiempo, no qué conviene optimizar. En un programa concurrente, acelerar la función
más caliente puede no mejorar nada (no está en el camino crítico) y acelerar otra un 20 % puede dar un 20 %.

## Mecanismo: profiling causal (Curtsinger y Berger, *Coz*, SOSP 2015) con regiones explícitas
- El código marca **regiones** (`defer causal.Region("parse")()`) y **puntos de progreso**
  (`causal.Progress("request")`).
- **Aceleración virtual**: para simular que la región R es un `s` % más rápida, mientras una goroutine está
  dentro de R la demora global crece `s` por unidad de tiempo y la deben todas las demás. Se lleva ese contador
  global y uno por goroutine; cada goroutine paga lo que debe (durmiendo, y volviendo a mirar porque mientras
  duerme se acumula más) en sus puntos de control, y la que ejecutó R se acredita lo suyo. Una goroutine que se desbloquea hereda el contador de quien la despertó (`causal.WaitGroup`,
  `causal.Mutex`, `causal.Chan`), así no paga demoras acumuladas mientras esperaba.
- **Tiempo efectivo** = tiempo real − demora global insertada. La ganancia predicha de acelerar R un `s` % es
  `1 − (efectivo_s / progreso_s) / (real_0 / progreso_0)`.
- **Dominio (puro)**: la contabilidad de demoras (créditos, deudas, herencia) y el análisis (ganancia por
  experimento, mediana de repeticiones, curva por región, interpolación y ranking). Sin reloj ni goroutines.

## Puertos
- `Clock`: hora actual y dormir (real en producción, falso en tests).
- `Store`: guardar y leer resultados de experimentos (JSON).
- La API pública `causal` es el adaptador que conecta el código instrumentado con el dominio.

## CLI
```
causalprof run [-speedups 0,10,20,30,40,50] [-reps 3] [-run REGEX] [-o FILE] [-json] PKG
causalprof report [-json] FILE
```
`run` ejecuta `go test` sobre el paquete: los tests que llaman a `causal.Profile` corren los experimentos y escriben
los resultados; luego se imprime el ranking. Códigos: 0 ok, 1 no hubo experimentos (ningún test llamó a
`causal.Profile` o no hubo progreso), 2 error de uso o de `go test`.

## Aceptación
- Sobre benchmarks con cuello de botella conocido (fork-join y pipeline de 3 etapas), la ganancia **predicha**
  por aceleración virtual coincide con la **real** (corriendo el benchmark con la región efectivamente más rápida)
  dentro de **±15 %** relativo, o ±3 puntos cuando la ganancia real es ~0 (regiones fuera del camino crítico).
- Tests de dominio: contabilidad de demoras sobre un simulador de eventos discretos y análisis.
