# Módulo `execution`

Levanta el sistema en contenedores con la cascada de P1 portada al producto: receta guardada, compose
del proyecto (HU-EJE-01), Railpack (HU-EJE-02), agente de reparación (HU-EJE-03, fuera del MVP:
`Repairer` nil) y flujo asistido (HU-EJE-04); receta reproducible (HU-EJE-05) y entorno seguro con
verificación de salud (HU-EJE-06). Cableado en `bunji generate` (etapas `ingest` → `execution` →
`seed`).

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-EJE-01.1 | I | pasa | `execution` `TestEJE01_1_ComposeUnchanged` |
| T-EJE-01.2 | I | pasa | `TestEJE01_2_WebServiceAndPort` |
| T-EJE-01.3 | I | pasa | `TestEJE01_3_ComposeFailureTriesRailpack` |
| T-EJE-02.1 | I | no ejecutable en la sesión (BL-001) | `TestEJE02_1_RailpackImageRuns` |
| T-EJE-02.2 | I | no ejecutable en la sesión (BL-001) | `TestEJE02_2_DatabaseReachableFromApp` |
| T-EJE-02.3 | I | no ejecutable en la sesión (BL-002) | `TestEJE02_3_FrontendReachesBackend` |
| T-EJE-04.1 | I | pasa | `TestEJE04_1_QuestionNamesVariableWithError` |
| T-EJE-04.2 | I | pasa | `TestEJE04_2_AnswerStaysInRecipe` |
| T-EJE-04.3 | I | pasa | `cli` `TestEJE04_3_NonInteractiveExitCode2` |
| T-EJE-05.1 | I | no ejecutable en la sesión (BL-001) | `TestEJE05_1_RecipeSavedWithKey` |
| T-EJE-05.2 | I | no ejecutable en la sesión (BL-001) | `TestEJE05_2_SecondRunWithoutLLM` |
| T-EJE-05.3 | I | no ejecutable en la sesión (BL-001) | `TestEJE05_3_DependencyChangeRevalidates` |
| T-EJE-05.4 | I | no ejecutable en la sesión (BL-001) | `TestEJE05_4_EditedPortIsRespected` |
| T-EJE-06.1 | I | no ejecutable en la sesión (BL-001) | `TestEJE06_1_GeneratedEnvironment` |
| T-EJE-06.2 | I | no ejecutable en la sesión (BL-001) | `TestEJE06_2_ActiveOnlyAfterValidAnswer` |
| T-EJE-06.3 | I | pasa | `TestEJE06_3_LogsSavedWhenStartFails`, `cli` `TestEJE06_3_BrokenStartSavesLogsExitCode2` |

- Las pruebas sobre F-LAR y F-RS están escritas según la especificación y corren en CI (red normal).
  Aquí fallan al construir: `composer install` no llega a GitHub y sale con código 100 (BL-001) y Maven
  no confía en la CA del proxy (BL-002).
- Extra U (lógica de cada criterio sin Docker): `cascade` `TestEJE01_ComposeFailureFallsBackToRailpack`,
  `TestEJE04_QuestionNamesVariableAndError`, `TestEJE04_AnswerKeptInRecipe`, `TestEJE05_ValidRecipeIsUsedAsIs`,
  `TestEJE05_StaleRecipeIsRevalidated`, `TestTypedQuestions`, `TestRepairerRunsBeforeAssistedFlow`,
  `TestServiceHintAskedBeforeBuild`, detección; `sandbox` `TestEJE06_GenerateEnv`,
  `TestEJE06_HealthActiveOnlyAfterValidAnswer`, `TestEJE06_HealthTimeout`, `TestEJE01_WebServiceAndPort`,
  `TestUpFailureSavesLogsOfEveryContainer`, builder y compose con dobles; `recipe` esquema, ida y vuelta,
  hash de lockfiles; `cli` `TestEJE04_JSONQuestionExitCode2`, `TestEJE04_TerminalQuestion`,
  `TestGenerateTargetFailuresExitCode2`.
- Extra I: `cli` `TestGenerateStartsSeedsAndStops` (generate completo sobre F-INC; al final no queda
  ningún contenedor).

## Paquetes y archivos

- `internal/execution/`: `doc.go`, `execution.go` (interfaces, tipos, `New`), `engine.go` (`Engine`),
  `system.go` (`System`, `LoadSystem`), `stage.go` (etapa del pipeline); pruebas I por fixture.
- `internal/execution/recipe/`: `recipe.go` (tipos), `file.go` (lectura, escritura y validación con el
  esquema embebido), `lock.go` (hash de lockfiles), `recipe.schema.json` (copia de
  `schemas/recipe.schema.json`, igualdad verificada por prueba).
- `internal/execution/sandbox/`: `command.go` (`Commander`), `compose.go` (CLI de `docker compose`),
  `render.go` (compose generado y archivo de sobrescritura), `railpack.go` (`Builder`), `env.go` y
  `dotenv.go` (entorno), `health.go` (verificación), `images.go` (imágenes por digest), `sandbox.go`
  y `files.go` (`Sandbox`).
- `internal/execution/cascade/`: `cascade.go` (orden de la cascada), `assisted.go` (bucle de Railpack,
  reparación y preguntas), `assist.go` (preguntas tipadas y aplicación de respuestas), `detect.go`
  (detección mínima de stack), `draft.go` (recetas iniciales).
- `internal/execution/executiontest/`: `Launcher`, `Asker`, `Clock`, `Commander`, `Repairer` (dobles),
  `Fixture`, `RemoveProject`, `RemoveImages`, `ProxyPatcher`/`SessionPatcher` (solo pruebas).
- `schemas/recipe.schema.json` (draft 2020-12).
- Fixtures: `testdata/fixtures/f-cmp/`, `f-inc/`, `f-lar/` (aplicación; `model.json` y
  `model-resources/` sin tocar), `f-rs/`; cada uno con `README.md`.
- `internal/cli/`: `generator.go` (etapas `execution` y `seed`, parada al final), `generate.go`
  (`--json`, preguntas en la terminal), `generate_target.go` (código 2 y salida JSON), `prompt.go`
  (preguntas en la terminal); `cmd/bunji/main.go` (cableado); `i18n/*.yaml` (`cli.question.*`,
  `cli.error.needs_answer|not_started|seed_failed|recipe_invalid`).

## API exportada

- `execution`: `Runner` (`Prepare(ctx, Project) (*Plan, error)`, `Start(ctx, *Plan) (*System, error)`,
  `Stop(ctx, *System)`); `Engine`, `New(Deps{Commander, Patcher, Checker, Repairer, MaxRepairs,
  Logger})`; `Project{Key, SrcDir, WorkDir, RecipePath, Env, Asker}`; `Plan{Recipe, Report}`;
  `System{Project, URL, HealthURL, Web, Framework, Compose, GeneratedEnv}` con `Exec`,
  `WebComponent`, `WebFramework`; `LoadSystem`; `ProjectName(key)`; `NewStage`, `Stage.Stop`,
  `RecipeArtifact`, `SystemArtifact`, `ReportArtifact`; alias `Question`, `QuestionError`, `Asker`,
  `Repairer`; errores `ErrNotStarted`, `ErrNeedsAnswer`, `ErrInvalidRecipe`, `ErrNotPrepared`.
- `recipe`: `Recipe` (`Runnable`, `Normalize`, `WebName`, `WebPort`, `Component`, `Clone`), `Compose`,
  `Component`, `Service`, `Health`, `Method`, `ServiceKind`; `Parse`, `Load`, `Encode`, `Save`,
  `Check`, `LockHash`, `Schema`; `ErrInvalid`, `ErrStale`, `ErrRead`.
- `sandbox`: `Sandbox` (`Build`, `Up`, `Down`, `SaveLogs`, `CheckTools`), `New(Options)`, `Target`,
  `Running`, `Failure` (etapa `prepare|build|start`, componente, log); `Compose` (`Up`, `Down`,
  `Services`, `Logs`, `Port`, `Exec`, `Exited`); `Builder`, `BuildRequest`, `PlanPatcher`,
  `RailpackVersion` (0.43.0); `GenerateEnv`, `EnvInput`, `Env`, `ParseDotenv`, `ReadExample`,
  `HasMail`; `Checker`, `Clock`, `SystemClock`; `RenderRecipe`, `RenderOverride`,
  `ParseProjectCompose`, `ProjectCompose.WebService`; `DatabaseService`, `MailCatcher`.
- `cascade`: `Cascade{Launcher, Asker, Repairer, MaxRepairs, Logger}.Run`, `Input`, `Result`,
  `Attempt`, `Launcher`, `Repairer`, `Asker`, `NonInteractive`, `Question`, `Kind` (`variable`,
  `version`, `command`, `build_variable`, `service`, `choice`), `QuestionError`, `Detect`, `Report`,
  `Component`, `ServiceHint`; `ErrNotStarted`, `ErrNeedsAnswer`, `ErrNoComponent`.

## Integraciones

- `ingest`: la etapa lee `ingest/src` (`SourceArtifact`) y busca la receta del dev en
  `.bunji/recipe.yml` de la copia.
- `pipeline`: `execution.Stage` escribe `recipe.yml`, `system.json` y `report.json`; los logs de los
  contenedores quedan en `execution/logs/<servicio>.log`.
- `seed`: lee `system.json` con `LoadSystem` y ejecuta comandos en el componente web.
- `cli`: `LocalGenerator` arma las etapas si hay `Runner` y para el sandbox al terminar; los errores
  `ErrNeedsAnswer`, `ErrNotStarted` y de `seed` salen con código 2 (`ErrTargetSystem`); `--json`
  escribe `status`, `questions` y `logs`.

## Decisiones dentro del margen

- **Docker por CLI:** `docker compose` y `docker buildx` en lugar de `github.com/moby/moby/client`
  (las filas de HU-EJE-01/02 nombran compose y Railpack CLI); sin dependencias nuevas. Los logs se
  leen con `docker compose logs`.
- **Detección de stack mínima** dentro de `cascade` (manifiestos, `.env.example`, nombres de
  dependencias, `server.port`, valores por defecto a `localhost`, P1-H01); HU-ANA-01 la reemplaza.
- **Receta:** se guarda en el espacio de trabajo (`execution/recipe.yml`, asociada a la clave). La del
  dev se lee de `.bunji/recipe.yml`; una receta solo con `answers` es válida y alimenta la cascada.
  Receta válida: se usa tal cual y su fallo es final (respeta ediciones, CA-EJE-05.4). Receta vieja:
  se revalida y, si falla, sigue la cascada. Las imágenes se reconstruyen en cada ejecución (P1-H04);
  los servicios usan imágenes oficiales por digest.
- **Preguntas tipadas:** `variable` (variable vacía de `.env.example` nombrada en los logs del
  arranque), `version` (`requires php|node|java` en la construcción), `command` (Railpack sin comando
  de arranque), `build_variable` (resto de fallos de construcción o arranque, P1-H06) y `service`
  (P1-H01). Una pregunta ya respondida no se repite: la cascada termina con `ErrNotStarted`. No se
  pregunta la ruta de salud: `/` por defecto y editable en la receta (`health.path`, P1-H02).
- **Entorno:** credenciales fijas del sandbox (`sandbox`/`sandbox`, base `app`) que solo existen en su
  red; `APP_KEY` (formato Laravel `base64:` de 32 bytes) y otras claves de aplicación nuevas con
  `crypto/rand` en cada arranque, sin guardarlas en la receta; correo a Mailpit (`mail:1025`) cuando
  `.env.example` configura correo. Precedencia: `.env.example` < sandbox < `config.yml` < receta.
- **Salud:** respuesta < 500 en la ruta de salud dentro del tiempo límite (180 s por defecto); la
  espera termina antes si un contenedor se detiene. Al fallar se guardan los logs de todos los
  servicios.
- **Sobrescritura de compose:** el servicio web publica su puerto en un puerto aleatorio de
  `127.0.0.1` (`!override`), los demás no publican (`!reset`) y todos llevan `bunji.run`.
- **`generate` para el sandbox al terminar** (la exploración y la réplica lo levantan con la receta).
- **Gancho de red de la sesión:** `sandbox.PlanPatcher` (nil en producción); el ajuste de proxy y CA
  vive solo en `executiontest.ProxyPatcher`, activado por `BUNJI_TEST_BUILD_PROXY` y
  `BUNJI_TEST_BUILD_CA`.
- **T-EJE-02.3:** la comunicación se comprueba desde el contenedor del frontend hacia `backend:8080`
  por nombre de servicio (la SPA en el navegador con mismo origen es HU-EJE-08).
- **T-EJE-05.3:** F-LAR no versiona `composer.lock`; el cambio es el lock que composer escribió en la
  imagen de la primera ejecución, copiado al proyecto.

## Problemas encontrados

- CI no instala la CLI de Railpack 0.43.0: las pruebas I que construyen fallan en `CheckTools` hasta
  agregar ese paso a `.github/workflows/ci.yml` (fuera del alcance de esta tarea).
- La salida `generate --json` aún no tiene esquema publicado en `schemas/` (CA-CLI-05.3); pendiente.
- En la sesión, mise (Railpack) no confía en la CA del proxy sin el `ProxyPatcher`; con él, Node
  construye.
- Docker Hub limitó las descargas anónimas (429) durante la sesión; las pruebas de F-CMP se
  ejecutaron al levantarse el límite.
- La copia de un fixture debe conservar los permisos de lectura: nginx (otro usuario del
  contenedor) respondía 403 con archivos 0600 (`executiontest.Fixture` copia los permisos).

## Espera de todos los componentes (Paso 0, B.1.a)

- `sandbox.WaitReady` espera, tras la verificación de salud del componente web, a que cada otro componente acepte
  conexiones TCP en su puerto publicado; un contenedor que sale detiene la espera con `ErrExited`.
- Causa probable del fallo de `TestEJE02_3_FrontendReachesBackend` en CI: el sistema se daba por iniciado cuando
  respondía el frontend y el backend de Spring seguía arrancando. No se pudo reproducir aquí (Maven, BL-002):
  hay que confirmarlo en una máquina con red normal.
- Pruebas: 3 U en `internal/execution/sandbox/ready_test.go`.

## HU-EJE-08: frontend con mismo origen (Paso 0)

- Receta: sección `gateway` (imagen Caddy 2.10 por digest, puerto, componente por defecto y rutas por prefijo) y
  `strip_origins` por componente, en el esquema y sus dos copias. Con gateway, la entrada web es el servicio `gateway`.
- Detección: variable de API del frontend (`VITE_*`, `REACT_APP_*`, `NEXT_PUBLIC_*`, `VUE_APP_*`) en su `.env.example`,
  o, si no hay variable, un origen de API escrito en el código (`API_ROOT = 'https://host/api'`).
- Hallazgo con un sistema real: un valor **vacío** para la variable no sirve como "mismo origen". Railpack y BuildKit lo
  tratan como no definido y el bundle quedó con `"UNSET"` (la prueba lo detectó). Solución: el frontend se compila con
  un origen marcador (`http://bunji-same-origin.invalid`) y un paso posterior (`Builder.stripOrigins`, imagen derivada
  con `sed` sobre los `.js`, `.mjs`, `.html` y `.css` de `/app`) lo borra. El mismo paso quita un origen fijo en el código.
- `execution/pending.json`: lista los orígenes fijos reemplazados (`hardcoded_api_url`) para la revisión (HU-REV-03); el
  marcador no cuenta. Es una salida de la etapa y siempre existe, aunque sea una lista vacía.
- `explore.TargetOf` conoce el puerto del gateway.
- Fixture `testdata/fixtures/f-split` (frontend Vite + backend Node sin dependencias): construye en la nube.

Pruebas (la spec nombra F-RS, cuyo build de Maven no corre en la nube, BL-002; se usó F-SPLIT y la variante de F-RS
queda por confirmar en una máquina con red normal):
- ✅ T-EJE-08.1 `TestEJE08_1_SPAReachesBackendThroughGateway` (I): `/api/health` llega al backend por el gateway y el
  bundle no trae `UNSET`, el marcador ni `localhost:3000`.
- ✅ T-EJE-08.2 `TestEJE08_2_NoCORSErrorsInTheBrowser` (I, Chromium local): sin peticiones fallidas ni errores de
  script. No se probó con una mutación que reintroduzca el CORS.
- ✅ T-EJE-08.3 `TestEJE08_3_HardcodedAPIURLIsReplaced` (I): URL fija reemplazada, API por el gateway y aviso en
  `pending.json`.
- U: detección, borrador, Caddyfile, servicio del gateway, paso de reescritura (también rechaza un origen con comilla) y
  `pending.json`.
- ☁ Pendiente de confirmar fuera de la nube: `TestEJE02_3_FrontendReachesBackend` y `TestDAT04_2_LoginThroughUIFRs` (F-RS).

# HU-EJE-03 · Agente de reparación

Pruebas: T-EJE-03.1 a 03.4 pasan con el lanzador simulado de `executiontest` y un LLM simulado, a nivel de la cascada
(el plan las pedía como I con Docker y F-LAR; esa variante se repite en una máquina con red normal, BL-001).
Detalle en `pruebas/HU-EJE-03.json`.

## Archivos

- `cascade/repair.go`: `LLMRepairer` (`NewLLMRepairer(gateway, logger)`), `WithTarget`/`TargetFrom` (la cascada pasa el
  destino por el contexto para que el agente sepa el directorio de trabajo y el código que no debe tocar).
- `cascade/repair_ops.go`: conjunto cerrado de operaciones (`set_build_variable`, `set_start_command`,
  `add_system_package`, `set_runtime_version`, `set_env`, `add_service`, `write_recipe_file`), cada una validada y
  aplicada sobre una copia de la receta que luego se valida contra su esquema.
- `cascade/repair_files.go`: `write_recipe_file` solo escribe dentro del directorio de trabajo (`os.Root`) y
  `treeHash` comprueba antes y después que el código fuente no cambió.
- `cascade/repair_log.go`: `repair-log.jsonl` con `{iteration, stage, component, error, operations, rejected}`.
- `assisted.go`: al llegar a `llm.ErrBudgetExceeded` el agente se apaga y sigue el flujo asistido (CA-EJE-03.2).

## Decisiones

- `add_system_package` fija `RAILPACK_BUILD_APT_PACKAGES` y `RAILPACK_DEPLOY_APT_PACKAGES`; la versión de runtime usa las
  mismas variables de Railpack que las preguntas del flujo asistido.
- El plan permitía escribir `.bunji/recipe.yml`; se rechaza porque está dentro de la copia del código y CA-EJE-03.3 dice
  que el agente nunca modifica el código del proyecto.
- El error y el log que ven el modelo y el registro pasan por el enmascarador de secretos de `telemetry`.
- Una respuesta inválida del modelo cuenta como una iteración sin cambios, no como error.

## Pendiente

- Cablear `LLMRepairer` en `cmd/bunji`: la pasarela se construye con la configuración de `config.yml`, que llega con
  HU-CLI-01 (parcial). `execution.Deps.Repairer` ya lo acepta.

# HU-EJE-07 · Procesos en segundo plano

Pruebas: T-EJE-07.3 pasa; las pruebas I 07.1 y 07.2 (`integration_background_test.go`) están escritas sobre F-LAR y se
corren en una máquina con red normal (BL-001), junto con sus equivalentes U, que sí pasan. Detalle en
`pruebas/HU-EJE-07.json`.

## Archivos

- `recipe`: `Process{name, component, command, source}` y `Scheduler{component, command}` (esquema en las dos copias).
- `cascade/processes.go`: `detectBackground` lee, en orden, el `Procfile` (todo salvo `web` y `release`), los comandos del
  adaptador (Laravel: `php artisan queue:work` si `QUEUE_CONNECTION` no es `sync`; `php artisan schedule:run` si
  `routes/console.php` o `app/Console/Kernel.php` programan tareas) y los scripts de `package.json` que parecen workers.
  Los dos primeros entran en la receta; el tercero queda como `Undeclared` en `report.json` y en `pending.json`
  (`{type: "undeclared_process", component, hint}`).
- `sandbox/render.go`: cada proceso es un servicio `proc-<nombre>` con la imagen y el entorno de su componente, su comando
  y `restart: unless-stopped`.
- `sandbox/scheduler.go`: `Scheduler` ejecuta su comando con `System.Exec` en cada tick de un `TickClock` (D-05); el
  motor lo inicia con el sistema (`execution/scheduler.go`) y lo detiene en `Stop`. `executiontest.TickClock` es el
  reloj controlable (`Advance`, `Pending`) y `Deps.TickClock` lo inyecta.

## Decisiones

- Los scripts con nombre de worker no se levantan solos: no se sabe cómo deben correr, así que se reportan.
- Un proceso que termina se reinicia; el chequeo de salud del arranque sigue fallando si un contenedor sale (`Exited`).
- Spring `@Scheduled` y similares no agregan nada: corren dentro del proceso web.
- No hay campo `processes:` en `config.yml`: el dev los declara en `.bunji/recipe.yml`, que ya respeta.

## Estado de HU-EJE-08

El estado del proyecto la daba por pendiente, pero ya estaba hecha (sección "HU-EJE-08" más arriba); se corrigió el estado.

## HU-EJE-09 — Aislamiento y recursos

Estado: hecha en el render, el reparto de redes, los límites y el barrido; las I con Docker están escritas y faltan por correr.

- `sandbox.Isolation{Limits, Simulators}` (opción de `sandbox.New` y `execution.Deps.Isolation`; nil deja todo como antes).
  `RenderIsolated` (y `RenderRecipe` como atajo sin aislamiento): red `sandbox` con `internal: true` para app, servicios y
  procesos, red `edge` solo para el punto de entrada y el contenedor de simuladores; solo el gateway publica puerto y solo en
  `127.0.0.1`; `mem_limit`, `cpus`, `pids_limit` en cada servicio; la etiqueta `bunji.run` también en las redes.
- `WithEntryGateway(rc)`: una receta Railpack sin gateway recibe uno delante del componente web, para que la app nunca necesite
  una ruta de salida para publicar su puerto; `Up` lo aplica y apunta la salud al gateway.
- Contenedor de simuladores (`SimulatorsService`): en ambas redes, IP fija en una subred /24 propia del proyecto
  (`10.77.<hash>.0/24`), y es el DNS de todos los demás servicios. Si es nil, la red interna simplemente no tiene salida.
- `config.Limits{MemoryMB, CPUs, PIDs}` (`limits.memory_mb|cpus|pids`, esquema en sus dos copias), `Config.ContainerLimits()`
  con defaults 1024 MB, 2 CPU y 512 procesos.
- `sandbox.Sweep` y `Engine.Sweep`: borran contenedores, redes y volúmenes con `bunji.run` cuyo run no está activo.
  La CLI debe llamarlo al arrancar (HU-CLI-01).
- Pruebas: T-EJE-09.1/.2/.3 (U) de render, límites, etiquetas y barrido pasan. I escritas en
  `integration_isolation_test.go` (conexión directa a 1.1.1.1 bloqueada, proceso que pasa de 512 MB muerto, nada que sobre tras `Stop`): falta correrlas.
- Límite: los proyectos con su propio compose (`method: compose`) solo reciben etiquetas y límites en este MVP; cerrar su red
  requeriría un gateway en el override. Se anota para la revisión.
- Pendiente: la imagen/comando del contenedor de simuladores (el proxy de HU-SIM-01 corre hoy en el proceso del dev) y pasar
  `Isolation` desde `bunji generate` con los límites de `config.yml`.

**Bug encontrado al correr EJE-09 con Docker real (2026-12-22).** Con el sandbox cerrado solo el gateway publica puerto,
pero `WaitReady` pedía a cada componente su puerto publicado, así que `bunji generate` esperaba hasta el plazo y fallaba.
Ahora `WaitReady` prueba el componente desde dentro de la red (`Compose.Probe`, un contenedor `alpine:3` con `nc -z` en
`<proyecto>_sandbox`) cuando no hay puerto publicado. Prueba U `TestEJE09_WaitReadyProbesFromInsideTheClosedNetwork`; las
tres I de EJE-09 pasan con Railpack (construcción por proxy con `BUNJI_TEST_BUILD_PROXY` apuntando a un reenviador en la
IP del puente de Docker, porque el proxy de la sesión escucha solo en `127.0.0.1`).

## Variables obligatorias leídas del código (HU-EJE-06, 2026-12-23)

django-ecommerce no trae `.env.example` y no arrancaba: `config('SECRET_KEY')` y otras cinco variables no tenían valor.
`sandbox.RequiredVars` reúne los nombres que el código lee sin valor por defecto: `os.environ['X']`, `config('X')` de
python-decouple y `ENV.fetch('X')` de Ruby. Los secretos reciben un valor aleatorio, las booleanas de decouple `False`, y
el resto no se define y se reporta en `Env.Missing`, así que la app nombra la variable en su error y el flujo asistido
pregunta por ella. `.env.example` manda. Nunca se lee un `.env`. No cubre django-environ ni `process.env` de Node (no
distingue si la variable es obligatoria). Pruebas U en `required_test.go`.

## Recetas escritas a mano (HU-EJE-05, 2026-12-23)

Una `.bunji/recipe.yml` escrita por el dev no lleva `lock_hash`, y `recipe.Check` la daba por vencida: si fallaba, la
cascada la descartaba y construía otra cosa, contra CA-EJE-05.4. Ahora sin `lock_hash` es válida y su fallo es final.
Además, cada intento fallido deja en el log la etapa, el componente y la línea del error. Prueba U
`TestEJE05_4_HandwrittenRecipeIsRespected`.

## Reinicio de los contenedores (HU-EJE-06, 2026-12-23)

Cuando el sistema ya está sano, `Compose.KeepAlive` les pone la política `on-failure:20`. Durante el arranque no se pone,
porque ahí un contenedor que termina es un fallo que la cascada debe ver.

## Bases y dependencias que el código fija (2026-12-24)

- **MongoDB (HU-DAT-01):** en Node, `mongo-redirect.cjs` manda toda conexión a la base del sandbox, aunque la dirección esté en
  el código. Probado con mongodb 3, 4 y 6 y mongoose 5 y 8, con `require` e `import` (el driver 3 no admite `import` con nombre).
- **Prisma (HU-EJE-02):** el cliente se genera en la construcción. Antes hacía falta el agente de reparación.
- **Receta escrita a mano:** si no nombra el framework, se detecta. Sin él no había lista de rutas.
- **Puerto de la aplicación (HU-EJE-06):** si un componente escucha un rato en un único puerto distinto del suyo, el arranque se
  corta y se repite con ese puerto. Antes se esperaba todo el plazo (180 s) y se gastaba una reparación.

## Construir y arrancar proyectos no vistos (2026-12-24)

- **Lo que lee el agente de reparación (HU-EJE-03):** el registro de los componentes va al final y con más espacio que el de los
  servicios, y recibe los manifiestos (`requirements.txt`, `pom.xml`…), nunca un `.env`. Hasta 5 reparaciones (antes 3).
- **PHP (HU-EJE-02):** versión, extensiones y driver de la base salen de `composer.lock`. La versión se elige con
  `RAILPACK_PACKAGES=php@X` y se quita del plan la compilación de PHP que eso añade. Si los paquetes son anteriores a toda imagen
  (laragigs), se resuelven otra vez dentro de `composer.json`. Composer rechaza por sus avisos de seguridad toda versión de un
  framework sin soporte; en ese caso se desactiva ese bloqueo.
- **Laravel (HU-EJE-06):** la construcción guarda la configuración en caché sin las variables del sandbox y la aplicación buscaba su
  base en `127.0.0.1`. `APP_CONFIG_CACHE` apunta a otra ruta. Los errores van al registro del contenedor (`LOG_CHANNEL`).
- **Java (HU-EJE-02):** se usa la versión de `pom.xml`. Si este nombra el compilador del PC de su autor (`C:\…\javac.exe`), se quita
  esa línea en la imagen; el proyecto no se toca.
- **`requirements.txt` que incluye otros (HU-EJE-02):** se instala con el proyecto completo.
- **Portada que falla sin datos (HU-EJE-06):** si `/` da un error propio de la aplicación y otra ruta responde por debajo de 500, el
  sistema está arriba y se cargan los datos. El criterio de CA-EJE-06.2 no cambia. Una ruta elegida por el dev se respeta.
- **Python 2 (HU-EJE-03):** Railpack no lo construye. Se dice así, sin gastar reparaciones.
- **Proyecto con su propio compose:** la receta guarda el framework del único servidor, y así hay usuarios de prueba e introspección.

## Lo que descubrieron las pruebas con Docker que no habían corrido (2026-12-24)

- **Procesos de fondo (HU-EJE-07):** las imágenes de Railpack tienen `bash -c` como entrada y la orden `sh -c "…"` arrancaba un intérprete
  vacío. Ningún trabajador de colas se ejecutó nunca, sin ningún error. Tampoco un componente con `command` en su receta.
- **Reinicio de los procesos de fondo:** conservan `unless-stopped`. La política de los demás (`on-failure`) no los traía de vuelta cuando
  terminaban bien, como hace el de Laravel.
- **Migración rota en Laravel (HU-DAT-01):** la imagen migra al arrancar y se detenía. Ahora arranca una vez sin migrar y la etapa de datos
  dice cuál falla.
- **Trazas en el registro de un fallo (CA-EJE-06.3):** quedan sus 3 primeras líneas; las demás tapaban la causa.
- **PHP sin `composer.lock` (HU-EJE-02):** se añaden las extensiones que Composer pide, una vuelta tras otra, sin gastar reparaciones. Si
  `composer.json` usa parches o paquetes en carpetas, Composer ve el proyecto completo.

## Proyectos de Python sin ayuda (2026-12-24)

- **Sin manifiesto (HU-ANA-01, HU-EJE-02):** el componente se reconoce por su código (`manage.py` de Django o un módulo que crea `Flask(`),
  solo si ningún manifiesto muestra un servidor. Sus paquetes salen de los `import` y de los ajustes de Django
  (`cascade/pysource`), con una tabla de nombres de PyPI. Un nombre desconocido no se instala, se avisa: cualquiera puede registrar en PyPI un
  paquete con el nombre de un módulo. Railpack no ve estos proyectos, así que el intérprete se copia dentro de la aplicación.
- **Paquetes de su época (HU-EJE-02):** si un componente de Python falla, se repite una vez, antes del agente, con
  `uv pip install --exclude-newer <fecha>` y un Python de entonces. La fecha es la del último commit que cambia algo más que textos o
  `.bunji/` (`commitDate` en `source.json`, fuera de la clave). La versión de Python mira también las versiones fijadas. Si el
  reintento queda peor (no construye lo que antes sí), se vuelve a la receta anterior. Sin fecha no se hace.
- **Límites elegidos:** Python 3.9 es el más antiguo, porque mise no pudo verificar el origen de los archivos de 3.8 (la API de
  GitHub respondió 403 en esta sesión) y esa verificación no se desactiva. Por eso ningún límite es anterior al 2021-01-15, cuando ya
  había paquetes compilados para 3.9.
- **Paquete olvidado (HU-EJE-02):** si el arranque dice que falta un módulo conocido, se instala, una vez cada uno.
- **Orden de inicio (HU-EJE-06):** Django usa `migrate` y `runserver` si no instala gunicorn o si `manage.py` está en una subcarpeta;
  Flask usa `flask run` con el `FLASK_APP` encontrado, y antes crea las tablas (migraciones o la orden del proyecto). Lo que ya
  arrancaba con Railpack no cambia.
- **Probado con Docker, sin agente ni respuestas:** arrancan Django-WebApp, job-web-demo (la portada da 500 hasta tener tablas), sayhello,
  albumy, bluelog, microblog, django-beginners-guide, simple-django-login-and-register, django-ecommerce y
  django-locallibrary-tutorial. flasky construye y pregunta por `SERVER_NAME`; Blog_mini es de Python 2.
- **Queda fuera:** proyectos con `poetry.lock`, `uv.lock` o `pdm.lock` no tienen reintento por época; tampoco una fábrica de Flask que
  exige argumentos.

## Base SQL escrita en el código (2026-12-24)

- **Python y Node (HU-DAT-01, CA-DAT-01.3):** si la receta tiene MySQL o PostgreSQL, los componentes de esos lenguajes y sus procesos de fondo
  cargan un archivo de solo lectura que manda toda conexión a la base del sandbox, aunque la dirección esté en el código. Cambia host,
  puerto, usuario, contraseña, base, socket y TLS; el resto de opciones queda. Python: `sql_redirect.py`, montado como `sitecustomize` en
  `PYTHONPATH` (ejecuta también el del proyecto). Node: `sql-redirect.cjs` con `NODE_OPTIONS`, junto al de MongoDB.
- **Probado contra MySQL 8.4 y PostgreSQL 17:** mysqlclient, PyMySQL, mysql-connector-python, aiomysql, psycopg2, psycopg 3 y asyncpg (Python 3.9 y
  3.13, versiones antiguas y actuales); mysql, mysql2, pg y postgres (Node 18 y 22;
  las versiones antiguas de los tres últimos, también con Node 14 o 12).
- **MySQL del sandbox:** arranca sin `ONLY_FULL_GROUP_BY`, que hacía fallar la portada de job-web-demo. Con el paquete `mysql` de Node usa
  `mysql_native_password`, el único método que ese paquete conoce.
- **Detección (HU-ANA-01):** si ningún otro archivo dice la base de un proyecto de Python, la da su código (`ENGINE` de Django, una URL o el
  `import` de un driver). No cuentan los comentarios ni las pruebas. Si algún ajuste de Django usa SQLite, solo cuentan los que carga `manage.py`.
- **Tablas de Flask (HU-DAT-01):** con Flask-SQLAlchemy y sin `migrations/`, si la base está vacía (servicio o archivo SQLite) se llama a
  `create_all()` antes de los comandos de datos. Un fallo es una advertencia.
- **Límites:** las sesiones de la réplica no montan estos archivos (igual que el de MongoDB), así que ahí la dirección del código sigue siendo
  la del autor. Tampoco se cambian el SQL que nombra otra base (`USE x`, `CREATE DATABASE`), un driver empaquetado en un bundle, `import` de
  postgres.js con Node anterior a 22.15, `mysql.connector.aio`, pg8000, el conector de MariaDB, `python -I` ni un `PYTHONPATH` puesto dentro de la orden.

**Dos ejecuciones a la vez (HU-EJE-09, 2026-12-24):** al empezar, `bunji generate` borraba los sandbox de cualquier otra en marcha. Cada proceso
anota ahora los suyos (`sandbox.Leases`) y la limpieza respeta los de un proceso vivo.

## Sondeo de 20 proyectos nuevos (2026-12-24)

Con el binario de ese día arrancaban 6 de 20 y mostraban su página 4. Causas corregidas en este paso:

- **HU-EJE-06:** `API_KEY=<API_KEY>` es un hueco, no un valor. Los secretos inventados para servicios externos son solo dígitos, así valen como número y
  como hexadecimal. `DATABASE_URL` se pone también si el código la lee sin valor por defecto y ningún archivo de ejemplo la nombra.
- **HU-EJE-02:** la vigilancia de puertos funcionaba solo en máquinas con IPv6.
- **HU-DAT-01:** la redirección de MongoDB fallaba en Node anterior a 16.9.
- **HU-DAT-03:** un texto cortado a mitad de una letra hacía fallar todos los datos sintéticos en PostgreSQL.

## PHP de páginas y Laravel anterior a 8 (HU-EJE-02, HU-DAT-01, HU-DAT-02, 2026-12-24)

- **Imagen** (`cascade/phpserver.go`, `sandbox/phpapache.go`): Railpack solo tiene PHP 8.2 o posterior y su servidor ignora `.htaccess`. Los proyectos de
  páginas y Laravel 7 o anterior usan la imagen oficial `php:X-apache`, fijada por digest; el resto del plan de Railpack (Composer, Node) queda igual.
  Laravel va con 7.4. Las páginas, con 8.2 si su código o su volcado de phpMyAdmin son de PHP 8, con 5.6 si solo usan `mysql_connect`, y con 7.4 si no.
- **Base escrita en el código** (`sandbox/mysql-proxy.php`): PHP no deja cambiar `mysqli` ni `PDO` desde fuera. Un programa pequeño habla el protocolo
  de MySQL en el socket y en los puertos locales 3306, 3307, 3308 y 8889 del contenedor, acepta cualquier usuario y contraseña, y conecta con la base del
  sandbox aunque el código le dé otro nombre (`USE`, `CREATE DATABASE`, `otra.tabla`). Se prefirió a crear en MySQL el usuario y la base del código: no hay
  que leerlos de ningún archivo, y la carga, la siembra y las sesiones siguen con una sola base. Va dentro de la imagen y no monta nada.
- **Composer:** ve el proyecto entero si `autoload` tiene `classmap`. La lista de paquetes se pasa al formato de Composer 1 para los Laravel que no entienden el
  de Composer 2.
- **Siembra:** se buscan también los seeders de `database/seeds`; el modelo de usuario sale de `auth.providers.users.model`, y si Tinker no tiene `--execute` el
  usuario se crea sin él. La contraseña de MySQL ya no va en la orden: su aviso se mezclaba con las filas y creaba una tabla falsa.
- **Datos sintéticos (HU-DAT-03):** el tipo de la columna manda sobre su nombre (`email_verified_at`, `password_client`), y para evitar un repetido solo cambian
  las columnas únicas.
- **Límites:** un servidor de base que no sea localhost ni salga de una variable, y PostgreSQL escrito en el código PHP, no se redirigen. En PHP 5.6 las
  extensiones que piden paquetes de Debian no se probaron. Laravel 5.4 o anterior tiene consultas que PHP 7.2 rechaza. Si un proyecto con migraciones trae además un
  volcado con otras tablas, el volcado no se carga. No se probó empaquetar para la réplica un sistema con Apache.

**Límite conocido (HU-EJE-09):** la red cerrada sale de 250 posibles (`10.77.x.0/24`). Dos ejecuciones simultáneas de proyectos distintos caen en la misma
1 de cada 250 veces y Docker la rechaza; repetir la segunda al terminar la primera lo resuelve. Las direcciones las fija una prueba.

## Versiones de Node, Ruby, Python y Java según el proyecto (2026-12-24)

- **Node (HU-EJE-02, `cascade/node*.go`):** manda lo que fija el proyecto (`.nvmrc`, `.tool-versions`, `engines` exacto). Si no, la versión con soporte
  largo del día del último commit, dentro de `engines`, de lo que admiten los paquetes de `package-lock.json` y de los topes de webpack 4
  (Node 16) y `node-sass`. El mínimo es Node 8. Sin archivo de bloqueo, npm usa `--before=<fecha>`. Webpack 4 con Node 17 o posterior recibe
  `--openssl-legacy-provider`. Los programas de los scripts que nadie declara se instalan con `--no-save`; `nodemon archivo` sin declarar pasa
  a `node archivo`, igual que `pm2 start` y `forever start`, que terminan y paran el contenedor. Railpack sirve `dist` de Vue CLI.
- **Node, tras un fallo:** conflicto de `peerDependencies`, archivo de bloqueo roto o desfasado, Python para compilar módulos nativos (gyp
  no funciona con el de la imagen; se añade 3.9), un Node anterior para esos módulos, o el actual si el código es más nuevo. Cada cosa, una vez.
- **Ruby (HU-EJE-02, `cascade/ruby*.go`):** versión de `.ruby-version`, `Gemfile` o `Gemfile.lock`; si no, la de su fecha que admite su Rails. Se
  instala el Bundler del archivo de bloqueo y las gemas se compilan con `-fpermissive` mediante un `gcc` propio de la construcción: ninguna
  variable añade una opción a todas. Las versiones que ya no se pueden instalar (`mimemagic`, `puma` anterior a 3.7) se cambian solo en el bloqueo de la
  imagen. Rails aplica sus migraciones antes de arrancar.
- **Python (HU-EJE-02, HU-EJE-06):** se respeta `requires-python`; una tabla une paquetes y bibliotecas del sistema (WeasyPrint, cairo, GDAL, libmagic…), y lo
  mismo se deduce del error si falta una. La lista de la imagen lleva `...`: sin eso, Railpack quitaba las bibliotecas que él encuentra. Si gunicorn
  nombra una carpeta de otra imagen (`chdir = "/code"`), se enlaza con la de aquí.
- **Java (HU-EJE-02):** `mvnw` y `gradlew` reciben el `JAVA_HOME` real; si no pueden ejecutarse aquí (faltan archivos, saltos de línea de Windows,
  descarga por HTTP) se usa la herramienta de la imagen. La versión sale también del compilador, de Gradle o de Spring Boot. Un `.war` de Spring Boot
  arranca solo. Las pruebas que no compilan se omiten.
- **Conexión SQL con Node 8:** `sql-redirect.cjs` usaba `URL` global, que no existe antes de Node 10.

**Bases de datos (HU-DAT-01, HU-ANA-01, 2026-12-24):** Rails usa la base del entorno `development` de `config/database.yml` y recibe `DATABASE_URL`. En Node, las
aplicaciones que hacen `USE otra` o escriben `otra.tabla` van a la base del sandbox, y Mongoose 4 también. Comprobado con `mysql` 2.18, `mysql2` 3 y
Mongoose 4.13 contra MySQL 8.4 y MongoDB 5.

## Cuarta medición a ciegas (2026-12-25)

Resultados y causas en `corrida-proyectos-reales.md` (undécima corrida); pruebas en `pruebas/HU-EJE-02.json` y `HU-EJE-06.json`. Son todas U: miran la
receta y el plan, no una construcción con Docker.

**Archivos nuevos**

| Archivo | Para qué | Exporta |
| --- | --- | --- |
| `cascade/olddatabase.go` | servidor de base de datos de la época del proyecto | — |
| `cascade/pythonoverrides.go` | primera versión compilada de un paquete de Python que ya no se puede construir | — |
| `cascade/rubyold.go` | Ruby 2.3 para Rails anterior a 4.2.8 | — |
| `sandbox/rubyimage.go` | plan de Railpack sobre la imagen oficial de Ruby | `RubyImage` |

`sandbox.OlderDatabase` (`images.go`) cambia un servicio de base por su versión anterior, y dice si había cambio.

**Decisiones**

- **Base antigua:** MySQL 8.4 pasa a 5.7 y PostgreSQL 17 a 11, solo si el registro muestra uno de los errores conocidos y una sola vez. Con Ruby antiguo se
  cambia desde el principio. Las imágenes van fijadas por digest.
- **Ruby 2.3:** se elige al detectar un Ruby 2.3 o anterior, o un Rails anterior a 4.2. Rails 4.2 llega a él tras el fallo de los enteros, que
  aparece como una recursión sin fin. Una recursión igual con otro Rails o con un Ruby posterior a 2.6 no cuenta.
- **PHP 7.1:** para Laravel anterior a 5.5, si `composer.json` lo admite.
- **Bundler:** la versión del archivo de bloqueo; si no la dice y Ruby es anterior a 2.6, 1.17.3 con Rails 4 o anterior y 2.3.27 con los demás.
- **Estilos:** `--ignore-scripts` es lo último que se prueba, y solo si Node se usa nada más que para compilar los estilos.
- **Secretos de Node (CA-EJE-06.1):** se genera el secreto de las sesiones que el código lee. Uno que solo activa un servicio (`if (process.env.X)`) queda
  sin valor, porque uno inventado mandaría la aplicación a ese servicio.

**Límites**

- La tabla de versiones compiladas de Python es fija y corta (11 paquetes) y vale para el Python más antiguo de la construcción.
- La versión anterior de la base solo existe para MySQL y PostgreSQL, y es una por motor.
- Ruby antiguo tiene una sola imagen: 2.3.
