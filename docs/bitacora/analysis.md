# Módulo `analysis`

Análisis estático del proyecto. Por ahora solo HU-ANA-01 (detección de stack); HU-ANA-02 a 06 siguen en H4.

## HU-ANA-01 · Detección de stack

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-ANA-01.1 | U | pasa | `TestANA01_1_ComponentsOfFRS`: React (variante vite, npm) en `frontend` y Spring (maven) en `backend`, con versión |
| T-ANA-01.2 | U | pasa | `TestANA01_2_DatabaseEngines`: F-LAR mysql, F-RS postgresql |
| T-ANA-01.3 | U | pasa | `TestANA01_3_EveryTechnologyPointsToAnExistingFile`: la evidencia de cada componente y motor existe (F-LAR, F-RS, F-UNK) |
| T-ANA-01.4 | U | pasa | `TestANA01_4_UnknownTechnologyIsNotGuessed`: F-UNK (Sinatra) queda `desconocido` y la sugerencia nombra `.bunji/config.yml` |

Extra: `TestANA01_Rules` (prioridades, TypeScript, lockfile pnpm, puerto de `process.env.PORT ?? N`, `server.port`
de Spring, compose y devcontainer, sitio estático), `TestANA01_RuleFilesAreValidated` (campo desconocido, regla
incompleta, regex mala: el error nombra el archivo), `TestStage_WritesStackJSONAfterIngest` (ingesta + etapa).

## Paquetes y archivos

- `internal/analysis`: `analysis.go` (contratos: `Detector`, `StackReport`, `Component`, `Database`, `Container`,
  `ServiceHint`, `Unknown`, `FrameworkUnknown`), `stage.go` (etapa `analysis`: entrada `ingest/src`, salida
  `analysis/stack.json`; `WriteStack`, `ReadStack`).
- `internal/analysis/stack`: `rules.go` (carga y validación estricta de los YAML), `detect.go` (recorrido hasta
  profundidad 3), `component.go`, `database.go`, `hints.go` (compose/devcontainer, correo, pistas de servicio RP-15,
  puerto de Node).
- `adapters/` (`embed.go`, `stack/*.yaml`): reglas de PHP, Java, Node, Python, otros lenguajes y bases de datos.
- `testdata/fixtures/f-unk`: Sinatra mínimo sin regla.

## Integración

- `cascade` dejó su detección propia: `Detect(root)` ahora usa `analysis/stack` y traduce (la variante de un
  frontend, `vite` o `create-react-app`, es su framework para la cascada; `desconocido` y `static` son `""`).
  `Cascade.Detector` permite inyectar otro detector y `Input.Stack` usa el reporte de la etapa. Las pruebas
  existentes de `cascade` pasan sin cambios.
- La etapa `execution` declara `analysis/stack.json` como entrada y lo pasa a la cascada; si falta, detecta sola.
  `LocalGenerator` agrega la etapa `analysis` entre `ingest` y `execution` (`GeneratorDeps.Detector`, por defecto las
  reglas embebidas).

## Decisiones

- La etapa vive en `internal/analysis` y no en `internal/cli` (el plan decía `cli/analysisstage.go`): la `cli` solo la
  cablea.
- `facts.json` llega con HU-ANA-04 (hechos del modelo); esta historia solo produce `stack.json`.
- Un manifiesto sin regla de framework da `Framework: "desconocido"` (nunca se adivina) y una entrada en `Unknown`.
  La sugerencia está en inglés dentro del dato; la traducción al dev se hará al mostrarla en la CLI.
- `config.yml` no tiene campo para declarar un framework: la sugerencia apunta a declarar cómo ejecutarlo y a agregar
  un adaptador (HU-ANA-06).
- Las bases de datos se normalizan (`pgsql`/`postgres` → `postgresql`, `mariadb` → `mysql`).

## Problemas

- Pruebas de integración con Docker de `execution` y `cli` no se pudieron repetir tras el cambio: Docker Hub (429) y
  `mise install` rechazaron las descargas de la sesión. Las pruebas U de `cascade` y `execution`, que ejercitan
  la nueva ruta, pasan.
