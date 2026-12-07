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

# HU-ANA-04 · Análisis estático declarativo (tree-sitter)

Pruebas (U, todas pasan): T-ANA-04.1a, 04.1b, 04.2, 04.3, más `TestANA04_AdaptersAreData` y
`TestANA04_QueryErrorsLeaveTheAdapterOut`. Detalle en `pruebas/HU-ANA-04.json`.

## Paquetes y archivos

- `internal/analysis/adapter`: tipos del adaptador YAML (`Adapter`, `Query`, `Scope`, `Attrs`, `Fact`, `Derive`) y
  `Load(fs.FS)`, que devuelve adaptadores y `[]LoadError`; YAML estricto (campos desconocidos fallan), el id debe
  coincidir con la carpeta y se salta `stack/`.
- `internal/analysis/treesitter`: `New(adapters, logger)` compila las consultas `.scm` (cgo,
  `tree-sitter/go-tree-sitter`; gramáticas php, java, javascript, typescript, tsx); `Extract` devuelve hechos
  ordenados y sin duplicados más los archivos no parseables. Plantillas `{var|filtro}` con filtros upper, lower,
  trim, unquote, kind, params y map:<tabla>. Campos de apoyo: `needs`, `split`, `derive`, `when`/`is`, `scope`,
  `group`/`attrs`.
- `adapters/{laravel,spring,react}`: reglas como datos, embebidas con `go:embed`.
- `analysis.NewStage(detector, extractors...)` escribe además `facts.json` y `unparsed.json`; `LocalGenerator` usa el
  extractor de tree-sitter por defecto.

## Decisiones

- Los hechos usan el vocabulario del modelo (`route:<MÉTODO> <uri>`, `field:<Scope>.<nombre>`; predicados `route`,
  `route.middleware`, `required`, `rule:<tipo>`, `type`), origen estático y evidencia `ruta:línea` con sha256.
- Un adaptador con una consulta inválida queda fuera y se informa; los demás siguen.
- Un archivo con error de sintaxis se registra en `unparsed` con su línea y no detiene el resto.

## Limitaciones conocidas

- Zod y Yup no están (la especificación dice "si aparecen"; F-RS no los usa).
- El adaptador React usa la gramática JavaScript: cubre `.js`/`.jsx`, no `.ts`/`.tsx`.
- Laravel: no se propagan prefijo ni middleware de los grupos de rutas.
- Spring: no se aplica el prefijo de `@RequestMapping` a nivel de clase.

# HU-ANA-03 · Importación de OpenAPI

Pruebas (U, todas pasan): T-ANA-03.1, 03.2, 03.3, más evidencia por línea y JSON/Swagger 2. Detalle en
`pruebas/HU-ANA-03.json`.

## Paquetes y archivos

- `internal/analysis/openapi`: `New(logger)` devuelve un `analysis.Extractor`. `find.go` busca `openapi.*` y
  `swagger.*` (json, yaml, yml) en la raíz o bajo `docs/`, y `api-docs.*` en cualquier carpeta (se saltan `.git`,
  `node_modules`, `vendor`, `target`, `build`, `dist`); `document.go` valida e importa por operación; `schema.go`
  resuelve `$ref` locales y emite tipo y restricciones; `yamlnode.go` son ayudas sobre `yaml.Node` para conservar
  líneas (JSON se lee con el mismo decodificador).
- `analysis.Source` y `Extraction.Sources`: lo que halló cada fuente (`importado`, `ausente`, `invalido` y detalle).
  La etapa escribe `analysis/sources.json` (nueva salida).
- `LocalGenerator` agrega el extractor OpenAPI antes del de tree-sitter.

## Decisiones

- Sujetos: `route:<MÉTODO> <ruta>` (predicado `route`, valor `operationId` o la propia operación) y
  `field:<MÉTODO> <ruta>.<campo>` para parámetros y propiedades del cuerpo. Predicados `type`, `required`,
  `rule:maxLength|minLength|pattern|minimum|maximum|enum` (enum con valores separados por coma).
- Evidencia de tipo `openapi`, `archivo:línea` del campo, con sha256 del documento.
- Un documento inválido (sintaxis, sin `openapi`/`swagger`, sin `paths`) se descarta con advertencia en el log y
  estado `invalido`; no falla el análisis.

## Limitaciones

- Solo `$ref` locales (`#/...`); no se siguen referencias a otros archivos.
- Pedir el documento al sistema en ejecución (endpoint declarado por el adaptador) queda para la etapa `introspect`
  (HU-ANA-02).
- No se combinan `allOf`/`oneOf`; las propiedades se leen del esquema directo.

# HU-ANA-05 · Extractor LLM de respaldo

Pruebas (U con `llmtest`, todas pasan): T-ANA-05.1, 05.2, 05.3, más selección determinista y contenido como dato.
Detalle en `pruebas/HU-ANA-05.json`.

## Paquetes y archivos

- `internal/analysis/llmextract`: `New(gateway, frameworksCubiertos, logger)` es un `analysis.Extractor`.
  `select.go` elige, en orden alfabético, los archivos relevantes (rutas, controladores, vistas, formularios) de los
  componentes cuyo framework no tiene adaptador, sin pruebas ni carpetas de dependencias; `extractor.go` pide los
  hechos por archivo (`Tier: fast`, `Stage: "analysis"`, tope de 32 KiB por archivo); `validate.go` acepta hecho por
  hecho.
- `analysis.Extraction.Pending` y la salida `analysis/llm-pending.json` (siempre se escribe, vacía si no hubo corte).
- `GeneratorDeps.LLM`: si viene, `LocalGenerator` agrega el extractor tras el de tree-sitter.

## Decisiones

- El contenido del archivo va entre `BEGIN FILE` y `END FILE`, y el prompt de sistema dice que es dato.
- El esquema que ve la pasarela es laxo (`{"facts": [...]}`) y cada hecho se valida en Go: sujeto `route:<MÉTODO> <uri>` o
  `field:<Ámbito>.<nombre>`, predicado conocido, valor no vacío y línea existente. Así un hecho inválido no tira
  la respuesta entera (el plan proponía `schemas/llm-facts.schema.json`; no se creó para no duplicar la regla).
- Origen `llm`, evidencia `llm` con `archivo:línea` y sha256; la confianza baja sale de `model.ConfidenceOf`.
- Al agotarse el presupuesto (`llm.ErrBudgetExceeded`) se detiene y el archivo en curso y los siguientes quedan
  pendientes. Una respuesta inválida de un archivo lo registra en `unparsed` y sigue.

## Limitaciones

- No se reenvían a la LLM los archivos que tree-sitter no pudo parsear (el extractor no ve `unparsed.json`).
- La CLI no pasa aún una pasarela real (HU-CLI-01 parcial); la prueba con el LLM real (E) queda diferida.

# HU-ANA-06 · Reglas extensibles por la comunidad

Pruebas: T-ANA-06.2 y 06.3 (U) pasan; T-ANA-06.1 (I) pasa en lo posible y queda parcial por BL-004. Detalle en
`pruebas/HU-ANA-06.json`.

## Paquetes y archivos

- `adapter.LoadAll(embedded, userDir) Loaded`: carga los adaptadores del binario y los de la carpeta del usuario
  (`<config del usuario>/bunji/adapters`, `cli.UserAdaptersDir`), sin recompilar. Devuelve adaptadores con su `Origin`
  (`embedded` o `user`), los problemas y el sistema de archivos combinado, del que el detector de stack lee también
  `stack/*.yaml`: un adaptador nuevo trae su regla de detección en la carpeta `stack/` del usuario.
- `adapter.LoadError` ahora tiene `Line` y `Column`; sale `archivo:línea:columna` para errores de YAML y de consultas
  `.scm` (`treesitter.New`).
- `bunji adapters [--json]` (`internal/cli/adapters.go`, `schemas/adapters.schema.json`, claves i18n en es y en).
- `LocalGenerator` y `cmd/bunji` usan `LoadAll` (`GeneratorDeps.AdaptersDir`, `Deps.AdaptersDir`); un adaptador que no
  carga se avisa en el log y no detiene el análisis.

## Decisiones

- Un adaptador del usuario con el id de uno embebido lo reemplaza entero; las reglas de stack se mezclan por nombre de archivo.
- No se creó `schemas/adapter.schema.json` para el YAML: la validación es la del cargador (campos desconocidos
  prohibidos, id = carpeta, versión, frameworks y lenguaje obligatorios).
- Límite documentado: un framework nuevo de un lenguaje ya compilado no requiere recompilar; un lenguaje nuevo sí.

## Problemas

- BL-004: F-UNK es Ruby y no hay gramática de Ruby (dependencia fuera del stack).
