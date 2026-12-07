# Bitácora — módulo `pipeline` (orquestador)

Hito H1. Historias HU-ORQ-01, HU-ORQ-02 y HU-ORQ-03 (sección "Módulos transversales"). HU-ORQ-04 (logs
estructurados sin secretos) vive en `telemetry` y la trabaja otro módulo; `pipeline` solo recibe el manejador.

## Historias y pruebas

| Historia | Estado | Pruebas de la especificación | Pruebas extra (etapas simuladas) |
| --- | --- | --- | --- |
| HU-ORQ-01 · Progreso y estado | Lógica implementada; pruebas I diferidas | T-ORQ-01.1 diferida, T-ORQ-01.2 diferida | 7 pasan |
| HU-ORQ-02 · Artefactos y orden | Lógica implementada; T-ORQ-02.1 diferida | T-ORQ-02.2 **pasa** (U), T-ORQ-02.1 diferida | 5 pasan |
| HU-ORQ-03 · Reanudación | Lógica implementada; pruebas I diferidas | T-ORQ-03.1 diferida, T-ORQ-03.2 diferida | 4 pasan |

Detalle por prueba (ID, resultado, duración, evidencia): `pruebas/HU-ORQ-01.json`, `HU-ORQ-02.json`,
`HU-ORQ-03.json`.

**Diferidas (D-04).** T-ORQ-01.1, T-ORQ-01.2, T-ORQ-02.1, T-ORQ-03.1 y T-ORQ-03.2 son tipo I y necesitan la
generación real de F-LAR o F-INC (etapas de H2 a H7). Se ejecutan al cerrar el hito que aporta esas etapas
(H6 para la exploración interrumpida). Mientras tanto, la misma lógica se verifica con pruebas extra (tipo U,
nombres `..._ExtraORQ0N...`) sobre una cadena simulada `ingest → analysis → execution → explore`.

Resumen de ejecución (`go test -count=1 -race ./internal/pipeline/...`): 17 pruebas de nivel superior (49 con
subpruebas), todas pasan; cobertura 89,4 % de `internal/pipeline/...`. `gofmt -l`, `go vet` y
`golangci-lint run ./internal/pipeline/...` sin incidencias. Se hizo una verificación por mutación: quitar la
limpieza del directorio, quitar el salto de etapas o ignorar las entradas en la validez del manifiesto hace
fallar las pruebas correspondientes.

## Paquetes y archivos

- `internal/pipeline/`
  - `doc.go` — comentario del paquete y estructura del espacio de trabajo.
  - `pipeline.go` — interfaces `Stage`, `EventSink`, `Clock`; `Config`, `Orchestrator`, `New`; errores centinela;
    validación de la configuración.
  - `artifact.go` — `ArtifactRef` y validación de nombres (etapa, clave de análisis, artefacto).
  - `workspace.go` — `Workspace`, rutas, lectura de `run.json`, escritura atómica.
  - `manifest.go` — `Manifest`, `ArtifactRecord`, lectura del manifiesto, resolución de entradas, validez para
    reanudar.
  - `hash.go` — SHA-256 de archivos y de árboles de directorio.
  - `tracker.go` — transiciones de `RunStatus`, persistencia en `run.json` y emisión de eventos.
  - `run.go` — `Orchestrator.Run`: ejecución por etapa, limpieza, log por etapa, manifiesto.
  - `env.go` — `StageEnv`.
  - `status.go` — tipos compartidos `RunStatus`, `StageStatus`, `StageState`, `Event` (sin cambios).
  - Pruebas: `chain_test.go` (cadena simulada), `orq02_test.go`, `artifacts_test.go`, `resume_test.go`,
    `status_test.go`, `schema_test.go`, `pipeline_test.go`.
- `internal/pipeline/pipelinetest/` — dobles de prueba: `Clock`, `Recorder`, `Stage`.
- `schemas/status.schema.json` — JSON Schema draft 2020-12 de `RunStatus` (contenido de `run.json` y salida de
  `status --json`).

## API exportada

### `pipeline`

| Elemento | Qué hace |
| --- | --- |
| `Stage` (interfaz) | Contrato de una etapa: `Name()`, `Inputs() []ArtifactRef`, `Outputs() []ArtifactRef`, `Run(ctx, StageEnv) error`. |
| `ArtifactRef{Stage, Name, FormatVersion}` | Artefacto de una etapa (ruta relativa con `/`, archivo o directorio) y versión de formato ≥ 1. `String()` da `etapa/nombre@vN`. |
| `StageEnv{Dir, Logger, Workspace}` | Lo que recibe la etapa: directorio vacío propio, logger con `stage=<nombre>` y el espacio de trabajo. `OutputPath(name)` y `InputPath(ref)` dan rutas en disco. |
| `EventSink` (interfaz) / `EventFunc` | Receptor de eventos (`Emit(Event)`), llamado en orden y de forma síncrona. `EventFunc` adapta una función. |
| `Clock` (interfaz) / `SystemClock` | Reloj inyectable; `SystemClock` usa la hora del sistema. |
| `HandlerFactory` | `func(io.Writer) slog.Handler`: construye el manejador del archivo de log de cada etapa. |
| `Config` | `Workspace` y `Stages` obligatorios; `Clock`, `Events`, `Logger`, `LogHandler`, `RunID` opcionales. |
| `New(Config) (*Orchestrator, error)` | Valida nombres únicos y seguros, que las salidas pertenezcan a su etapa y el orden (una etapa no lee de otra posterior ni de sí misma). |
| `(*Orchestrator).Run(ctx) (RunStatus, error)` | Ejecuta las etapas en orden; salta las que tienen manifiesto válido; para en la primera que no inicia o falla. Devuelve el estado final, también guardado en `run.json`. |
| `Workspace` | `NewWorkspace(root)`, `DefaultWorkspace(os.UserCacheDir, clave)` → `<cache>/camtidev/<clave>`. Rutas: `Root`, `AnalysisKey`, `StageDir`, `LogPath` (`logs/<etapa>.log`), `StatusPath` (`run.json`), `ArtifactPath`. |
| `(Workspace).ReadStatus(ctx)` | Lee `run.json`; `ErrNoStatus` si no existe. Es lo que usa `camtidev status`. |
| `(Workspace).ReadManifest(ctx, etapa)` | Lee `<etapa>/.manifest.json`; `ErrInvalidManifest` si falta o no corresponde. |
| `Manifest`, `ArtifactRecord`, `ManifestFormatVersion` | Manifiesto canónico por etapa: entradas y salidas con versión de formato y SHA-256, sin marcas de tiempo. |
| Errores | `ErrInvalidConfig`, `ErrInvalidName`, `ErrStageOrder`, `ErrMissingInput`, `ErrMissingOutput`, `ErrStageFailed`, `ErrInvalidManifest`, `ErrNoStatus`. |

### `pipelinetest`

| Elemento | Qué hace |
| --- | --- |
| `NewClock(start, step) *Clock` | Reloj controlable: cada `Now()` devuelve la hora y avanza `step`; `Advance(d)`. |
| `Recorder` | `EventSink` que guarda los eventos; `Events()` y `Trace()` (`"kind:stage"`). |
| `Stage` | Etapa simulada configurable (`StageName`, `In`, `Out`, `RunFunc`); por defecto `WriteOutputs` escribe cada salida de forma determinista a partir de sus entradas; `Calls()` cuenta ejecuciones. |

## Integraciones con otros módulos

- **CLI (HU-CLI-05).** Progreso: pasar `Config.Events = pipeline.EventFunc(func(e pipeline.Event) {...})`
  e imprimir `e.Stage` en `stage_started` (T-CLI-05.4). `status`: `DefaultWorkspace(os.UserCacheDir, clave)`
  y `ReadStatus(ctx)`; `status --json` imprime el `RunStatus` tal cual, que valida contra
  `schemas/status.schema.json` (T-CLI-05.3; la prueba de esquema de este módulo ya lo comprueba).
- **telemetry (HU-ORQ-04).** El CLI pasa como `Config.LogHandler` el manejador JSON que enmascara secretos y como
  `Config.Logger` el logger general. El logger de cada etapa escribe en ambos (`slog.NewMultiHandler`) con el
  atributo `stage`. Sin `LogHandler` se usa `slog.NewJSONHandler`, que **no** enmascara: el CLI debe inyectar el
  de `telemetry`.
- **Etapas reales (H2 a H7).** Cada módulo implementa `Stage` y declara sus artefactos; el orquestador no conoce su
  lógica. Las pruebas I diferidas se escriben al llegar esas etapas.
- **Consumo (HU-OBS-03.1).** `RunStatus.Warnings` existe pero `pipeline` no lo llena todavía; queda para quien
  integre las alertas de consumo.

## Decisiones dentro del margen de la especificación

1. **Manifiesto por etapa** en `<etapa>/.manifest.json`, escrito al final y de forma atómica (temporal + rename).
   Una carpeta sin manifiesto válido significa etapa interrumpida: se borra y se repite desde cero (CA-ORQ-03.2).
   El nombre `.manifest.json` queda reservado en cada etapa y `logs` como nombre de etapa.
2. **Validez para reanudar:** el manifiesto debe coincidir con las salidas declaradas (nombre y versión), con el
   SHA-256 actual de cada salida y con los registros actuales de las entradas. Así un cambio aguas arriba, un
   artefacto alterado o una nueva versión de formato invalidan la etapa y las que dependen de ella; si una etapa
   repetida produce lo mismo, las siguientes se siguen reutilizando.
3. **Entrada faltante (CA-ORQ-02.2):** la etapa no se inicia (`Run` no se llama y su carpeta no se toca), queda en
   `failed` con el motivo que nombra el artefacto (`execution/recipe.json@v1`) y sin `startedAt`; las etapas
   siguientes quedan `pending`. Una entrada es válida solo si la etapa productora tiene manifiesto, lo lista con la
   misma versión de formato y el contenido conserva su hash.
4. **Artefactos directorio:** se aceptan; su hash cubre las rutas relativas ordenadas y el hash de cada archivo.
5. **Marcas de tiempo** solo en `run.json` (en UTC, del reloj inyectado). Manifiestos y artefactos son canónicos:
   dos ejecuciones con relojes distintos dan bytes idénticos.
6. **Etapa saltada:** conserva el `StageStatus` de la ejecución anterior (tiempos y duración) si estaba
   `completed`; si no hay registro, queda `completed` con duración 0. Se emite `stage_skipped`.
7. **Log por etapa** en `logs/<etapa>.log`, truncado en cada intento (la ejecución limpia arranca con log limpio).
8. **Cancelación:** si el contexto se cancela durante una etapa, esa etapa queda `failed` con el motivo; si se
   cancela antes, la etapa queda `pending`. Un proceso muerto deja `running` en `run.json`; la siguiente ejecución
   lo reemplaza.
9. **Reanudación implícita:** no hay modo "forzar"; `Run` sobre el mismo espacio de trabajo siempre reutiliza los
   artefactos válidos. Borrar la carpeta de una etapa la fuerza a repetirse.
10. **RunID** por defecto derivado del reloj (`20060102T150405.000000000Z`); el CLI puede pasar uno propio.
11. **Esquema `status.schema.json`:** `additionalProperties: false`, `formatVersion` constante 1, estados
    enumerados, fechas `date-time`, y una etapa `failed` exige `reason` y `logPath` (CA-ORQ-01.2).

## Problemas encontrados

- Ninguno bloqueante. Las cinco pruebas I de estas historias quedan diferidas por D-04 hasta que existan las
  etapas reales; H1 no puede darse por terminado con ellas pendientes si se consideran de su alcance (ver regla
  D-04), lo que conviene confirmar en el índice del hito.

## Reanudación con sistema vivo (Paso 0, B.2)

- Defecto: al reanudar `generate`, la etapa `execution` se reutilizaba (manifiesto válido) pero sus contenedores
  ya no existían y `explore` fallaba.
- Solución: interfaz opcional `pipeline.Reviver` (`Revive(ctx, env)`). El orquestador revive las etapas reutilizadas
  que la implementan justo antes de ejecutar la primera etapa posterior que sí corre; si no hay nada que ejecutar
  no revive nada, y si `Revive` falla la etapa se ejecuta de nuevo desde un directorio limpio.
- `execution.Stage.Revive` carga la receta guardada en `execution/recipe.yml` y llama a `Runner.Start`; no hace
  preguntas ni usa el LLM.
- Pruebas: 3 U en `internal/pipeline/revive_test.go`, 2 U en `internal/execution/revive_test.go` y 1 I
  (`TestORQ03_ReviveRestartsSystemAfterProcessDeath`, F-CMP real). T-ORQ-03.1 y 03.2 siguen diferidas (D-04).

