# Módulo `explore` (paso 2 del MVP reducido)

Recorre el sistema levantado con Chromium (chromedp): login por la interfaz con el usuario de cada
rol, enlaces y visita directa de las rutas conocidas por rol (HU-EXP-01), clasificación de rutas
por fallos técnicos (HU-EXP-05), evidencia por elemento, estado y acción (HU-EXP-06) y texto de la
app como dato (HU-EXP-09). Produce `model.Input` para el `Builder` del modelo. HU-EXP-02, 03, 04, 07
y 08 quedan fuera del MVP reducido; se mantiene un tope simple de estados y tiempo.

Incluye la app de demo sintética `testdata/fixtures/f-demo` (D-13): CRM en Node 22 con Express y
HTML renderizado en el servidor, login propio con sesión, roles `admin` y `staff`, CRUD de clientes
con validación en HTML y servidor (`required`, `email`, correo único, mensajes con
`aria-describedby`), página solo para `admin`, un modal y dos pestañas, datos en memoria sembrados de
forma determinista. Se construye con Railpack.

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-EXP-01.1 | A | pasa (F-DEMO) | `TestEXP01_1_TwoSessionsThroughUI` |
| T-EXP-01.2 | A | pasa (F-DEMO) | `TestEXP01_2_AdminOnlyRoute` |
| T-EXP-01.3 | A | pasa (F-DEMO, 100% por rol) | `TestEXP01_3_CoverageFullPerRole` |
| T-EXP-01.4 | A | pasa (F-DEMO) | `TestEXP01_4_ExcludedRouteGetsNoVisitFDemo` |
| T-EXP-05.1 | A | pasa (F-INC) | `TestEXP05_1_ErrorsWithEvidence` |
| T-EXP-05.2 | A | pasa (F-INC) | `TestEXP05_2_UnlinkedRouteUnreachable` |
| T-EXP-05.3 | A | pasa (F-DEMO) | `TestEXP05_3_AllFunctional` |
| T-EXP-06.1 | A | pasa (F-DEMO) | `TestEXP06_1_ElementsComplete` |
| T-EXP-06.2 | A | pasa (F-DEMO) | `TestEXP06_2_ScreenshotPerState` |
| T-EXP-06.3 | A | pasa con el POST del login; «guardar un cliente» diferida | `TestEXP06_3_LoginPostOnItsAction` |
| T-EXP-09.1 | A | pasa (nota en F-DEMO en lugar de F-INJ) | `TestEXP09_1_InstructionTextIsContent` |
| T-DAT-04.2 | A | pasa en F-DEMO; F-LAR y F-RS no ejecutables (BL-001, BL-002) | `TestDAT04_2_LoginThroughUI{FDemo,FLar,FRs}` |
| T-EXP-02.1 | A | sin correr en F-DEMO (BL-005); pasa con Chromium real en `TestCrawlStatesInBrowser` | `TestEXP02_1_PanelModalAndTabs` |
| T-EXP-02.2 | A | sin correr en F-DEMO (BL-005); pasa con Chromium real en `TestCrawlStatesInBrowser` | `TestEXP02_2_DetailsAreOneState` |
| T-EXP-02.3 | U | pasa | `TestEXP02_3_GranularityChangesStateCount` |
| T-EXP-02.4 | A | sin correr en F-DEMO (BL-005); pasa con Chromium real en `TestCrawlStatesInBrowser` | `TestEXP02_4_EveryStateHasIncomingTransition` |
| T-EXP-08.1 | A | sin correr en F-DEMO (BL-005); pasa con Chromium real en `TestCrawlMaxStatesInBrowser` | `TestEXP08_1_MaxFiveStatesFDemo` |
| T-EXP-08.2 | A | pasa (Chromium real, dos páginas con httptest) | `TestCrawlStatesInBrowser` |
| T-EXP-03.1 | A | sin correr en F-LAR (BL-001, BL-005); pasa con Chromium real en `TestProbeFormInBrowser` | `TestEXP03_1_FourSubmissionsFLar` |
| T-EXP-03.2 | A | sin correr en F-LAR (BL-001, BL-005); pasa con Chromium real en `TestProbeFormInBrowser` | `TestEXP03_2_MessagesFLar` |
| T-EXP-03.3 | A | sin correr en F-LAR (BL-001, BL-005); pasa en U con el constructor real | `TestEXP03_3_DiscrepancyFLar` |
| T-EXP-07.1 | A | sin fixture sin formularios; pasa en U | `TestEXP07_1_NoFormsNoLLM` |
| T-EXP-07.2 | A | sin correr en F-LAR (BL-001, BL-005); pasa en U | `TestEXP07_2_StrongOnceFLar` |
| T-EXP-07.3 | A | sin correr en F-LAR (BL-001, BL-005); pasa en U | `TestEXP07_3_BudgetFLar` |
| T-EXP-04.1 | A | sin correr en F-LAR (BL-001, BL-005); pasa con Chromium real en `TestDestructiveInBrowser` y en U | `TestEXP04_1_DeleteCustomerFLar` |
| T-EXP-04.2 | A | sin correr en F-LAR (BL-001, BL-005); pasa en U | `TestEXP04_2_TwoExplorationsFLar` |

- Las pruebas de la especificación nombran F-LAR; por D-13 la demo es F-DEMO y F-LAR no se construye
  en la sesión (BL-001). T-EXP-05.1 y 05.2 usan F-INC, como dice la especificación.
- Extra U con el sitio grabado de `exploretest` (sin navegador, red ni hora real): una prueba por CA
  de cada historia (`TestEXP01_*`, `TestEXP05_*`, `TestEXP06_*`, `TestEXP09_1_*`), límites de estados
  y tiempo con reloj inyectado, login rechazado sin filtrar la contraseña, enlaces de cierre de sesión
  no seguidos, modelo válido y determinista, visitante anónimo sin roles, etapa del pipeline
  (`TestStageWritesArtifacts`) y funciones de rutas y contenido.
- Extra I (`internal/explore/chrome`, Chromium real sobre `httptest`): elementos desde el árbol de
  accesibilidad con selector y caja, POST y redirección del login, aislamiento de cookies entre
  pestañas, huella igual para páginas que solo difieren en datos, 500, error de JavaScript, petición
  fallida, pantalla en blanco y tiempo agotado.
- Extra A (`internal/cli` `TestGenerateExploresAndSavesModel`): `generate` sobre F-DEMO de punta a
  punta (ingest, execution, seed, explore, model); 7 pantallas, 7 estados, 67 elementos, 10 campos,
  82 transiciones; el modelo carga y verifica sus evidencias; no queda ningún contenedor.
- Las A corren con el navegador en contenedor (como en CI) y con el Chromium local; las dos pasan.
- JSON: `pruebas/HU-EXP-01.json`, `HU-EXP-05.json`, `HU-EXP-06.json`, `HU-EXP-09.json` y
  `HU-DAT-04.json` (T-DAT-04.2).

## Paquetes y archivos

- `internal/explore/`: `doc.go`, `explore.go` (interfaces, tipos de entrada, `New`), `page.go`
  (página y elementos), `report.go` (reporte y registros de red), `crawl.go` (recorrido por rol),
  `login.go`, `visit.go`, `routes.go` (patrones, exclusión, enlaces), `content.go`, `record.go` y
  `finish.go` (entidades y afirmaciones del modelo), `result.go` (estado de rutas y cobertura),
  `stage.go` (etapa `explore`); pruebas U, `acceptance_*_test.go`.
- `internal/explore/chrome/`: `chrome.go` (`Browser`, pestañas), `events.go` (red, excepciones y
  diálogos por CDP), `snapshot.go` y `scripts.go` (árbol de accesibilidad, descripción de elementos,
  texto, huella), `launch.go` (lanzadores local y en contenedor); `integration_test.go`.
- `internal/explore/chrome/chrometest/`: elige el navegador de las pruebas I y A.
- `internal/explore/exploretest/`: sitio grabado con forma de F-DEMO y lanzador simulado.
- `internal/cli/modelstage.go`: etapa `model`; `generator.go` y `cmd/bunji/main.go` la conectan.
- `testdata/fixtures/f-demo/`: `server.js`, `lib/data.js`, `lib/views.js`, `public/`, `package.json`,
  `package-lock.json`, `.bunji/config.yml`, `README.md`.

## API exportada

- `Explorer.Explore(ctx, Input) (*Result, error)`; `Crawler` y `New(Deps{Browser, Clock, Logger})`.
- `Browser.Open(ctx) (Tab, error)`; `Tab.Visit`, `Tab.Submit(ctx, []Fill, submit)`, `Tab.Close`.
- `Launcher.Launch(ctx, Target) (Session, error)`; `Session` (navegador con `BaseURL` y `Close`);
  `Target{HostURL, Network, InternalURL}`; `TargetOf(sys, recipe)`.
- `Input{AnalysisKey, BaseURL, Roles, Routes, Exclude, LoginPath, Limits}`, `Role`, `Limits`, `Clock`.
- `Page`, `Element`, `Box`, `Request`, `Fill`.
- `Result{Model, Report, Screenshots, Network}`; `Report{Logins, Routes, Coverage, Excluded, Content,
  States, Visits, Stopped, Pending}`, `Login`, `RouteReport`, `Coverage`, `Content`, `Problem`,
  `NetworkRecord`, `EncodeRecord`; enumeraciones `ProblemKind`, `RouteStatus` (`functional`, `error`,
  `unreachable`), `Access`, `StopMaxStates`, `StopTimeout`, `AnonymousRole`.
- `NewStage(StageOptions{Launcher, Exclude, Limits, Clock})`: etapa `explore`; entradas
  `execution/system.json`, `execution/recipe.yml`, `seed/users.json`; salidas `model-input.json`,
  `evidence/`, `evidence-index.json`, `report.json`. `Write(ctx, dir, res)`; `InputArtifact`,
  `EvidenceArtifact`, `IndexArtifact`, `ReportArtifact`.
- Errores: `ErrInvalidInput`, `ErrBrowser` (la CLI lo traduce con `cli.error.browser_failed`).
- `chrome`: `NewBrowser(allocCtx, Options)`, `Options{PageTimeout, Quiet, Settle}`, `LocalLauncher`,
  `ContainerLauncher`, `Launched`, `Image` (headless-shell 156.0.8078.12 por digest),
  `EnvTestChromium`.

## Integraciones

- `execution`: `LoadSystem` y la receta dan URL del host, proyecto (red `<proyecto>_default`),
  servicio web y puerto del contenedor.
- `seed`: `users.json` da el primer usuario de cada rol, con la contraseña generada o declarada.
- `model`: IDs por clave natural, `Claim` con origen `sandbox`; capturas por ID de estado con su hash
  en `evidence-index.json` (D-06); registros de red con hash. Prueba: `TestEXP_ModelHasScreensRolesTransitions`,
  `TestStageWritesArtifacts` (`VerifyEvidence`) y la A de `generate`.
- `cli`: `GeneratorDeps.Launcher`; con él, `generate` agrega `explore` y `model` después de `seed`;
  el sandbox sigue arriba durante la exploración y se detiene al final; el navegador se detiene antes.
  `config.yml` aporta `exclude_paths` y `explore.max_states`/`timeout_minutes`.
- `go.mod`: `github.com/chromedp/chromedp v0.21.0` (2026-10-11) y `github.com/chromedp/cdproto
  v0.157.8` (2026-10-05), más su dependencia `github.com/go-json-experiment/json`.

## Decisiones dentro del margen

- **Navegador:** producción usa `chromedp/headless-shell` fijado por digest en la red del sandbox, con
  el puerto de DevTools publicado solo en `127.0.0.1` y el asignador remoto. Las pruebas usan el
  Chromium local si `BUNJI_TEST_CHROMIUM` está definida (sesión) y el contenedor si no (CI); las
  pruebas sobre `httptest` ponen el contenedor en la red `host`.
- **Nombre del servicio:** Chromium fuerza HTTPS en nombres bajo un TLD con HSTS precargado (un
  servicio `app` cae en `.app`), así que el lanzador resuelve el servicio a su IP dentro de la red
  (`getent` en el contenedor del navegador) y además desactiva `HttpsUpgrades`.
- **Rutas conocidas:** las que alcanza un enlace o el login, más las declaradas en `Input.Routes`. Sin
  el análisis (HU-ANA fuera del MVP), `generate` no declara rutas, así que «inaccesible» solo aparece
  cuando otra fuente las declara (en las pruebas, F-INC con `/oculta`).
- **Patrones:** un segmento numérico, UUID o hexadecimal largo es `{id}`; se visita una muestra por
  patrón (la primera encontrada). Así el detalle de 20 clientes es una ruta.
- **Acceso:** 401, 403, 404 o redirección a otra ruta (por ejemplo, al login) es «denegado»; se visita
  con cada rol toda ruta conocida. La cobertura es rutas visitadas sobre conocidas, por rol.
- **Login:** campo de contraseña, campo de usuario anterior en el mismo formulario y botón de envío
  de ese formulario; solo desde la lista de elementos. Éxito: estado < 400, sin campo de contraseña y
  sin fallos. Los enlaces de cierre de sesión no se siguen; el cierre por formulario no se pulsa.
- **Acciones ejecutadas:** visitas y el envío del login. No se envían formularios ni se pulsan
  botones (HU-EXP-03/04 fuera del MVP); por eso T-EXP-06.3 se verifica con el POST del login.
- **Estados:** uno por pantalla y huella (SHA-256 de roles estructurales y rol + nombre de controles;
  sin textos, enlaces ni valores). Modales y pestañas no se abren (HU-EXP-02).
- **Fallos (CA-EXP-05.1):** 5xx del documento, excepción no capturada, petición fallida o con 5xx,
  árbol sin texto ni controles tras la carga y tiempo agotado (20 s por página).
- **Evidencia determinista:** las URL de la red se guardan relativas al sistema y el ID de petición es
  hash de rol, acción, orden y petición, así el modelo no depende del host ni de los IDs de Chromium.
- **Contenido como dato:** el texto de la página (incluido el oculto) solo se lee; el que se dirige a
  una IA se guarda en el reporte y como hecho `content:instruction:<n>` de la pantalla.
- **Hechos del modelo:** pantalla `title`, `roles`, `tech_status`, `explore_status`, `access:<rol>`,
  `error:<tipo>`; estado `observed_by:<rol>`; campo `type`, `required`, `rule:*` desde atributos HTML;
  acción `request:<rol>:<método> <ruta>`. Un predicado por valor, para no crear discrepancias falsas.
- **Sin roles en `config.yml`:** una visita anónima con el rol `anonymous`.
- **Etapa `model`** en `internal/cli` (el paquete `model` no puede importar `pipeline`): construye,
  guarda, copia las evidencias y ejecuta `VerifyEvidence`.

## HU-EXP-02 — estados de una pantalla (2026-12-17)

- **Qué se pulsa:** botones con `aria-haspopup`, `data-bs-toggle`/`data-toggle` de modal o dropdown,
  `aria-controls` con `aria-expanded`, `role="tab"`, `role="menuitem"` y botones `type="button"` (o
  `submit` fuera de un formulario). Nunca acciones destructivas ni la pantalla de login. Una vez por
  rol y estado, con recarga de la ruta antes de cada clic si el anterior cambió la página.
- **Tipo de estado:** `modal` si abre un diálogo, `tab`, `menu` o `dropdown` según el control; un clic
  que navega a otra ruta se sigue como un enlace.
- **Granularidad (`explore.granularity` en `config.yml`, CA-EXP-02.3):** `fine` (por defecto) usa la
  huella con rol y nombre de los controles y cada pestaña es un estado propio; `coarse` usa solo los
  roles, sin nombres: las pestañas con el mismo tipo de controles quedan en un estado. En el sitio de
  prueba de `states_test.go`, `fine` da 2 estados de pestaña y `coarse` 1 (un estado menos en total).
- **Datos distintos, un estado (CA-EXP-02.2):** las rutas con IDs se agrupan por patrón y la huella no
  lleva textos ni valores.
- **Frontera:** si un tope corta la exploración, los clics que faltaban quedan en el reporte y en
  `explore/pending.json` (rol, ruta, estado, acción y selector).

## HU-EXP-08 — límites (2026-12-17)

- **Topes:** `explore.max_states` y `explore.timeout_minutes` (ya existían en `config.yml`; el plan
  dice `max_duration`, se mantuvo el nombre publicado para no romper archivos existentes). Se
  comprueban antes de cada visita y de cada clic con el reloj inyectado, así un tope de 5 da 5 estados.
- **Pendientes:** `explore/pending.json` se escribe siempre: `stopped`, `visits` (rol y ruta) y
  `clicks` (frontera de HU-EXP-02); listas vacías si no se cortó nada. El reporte trae lo mismo y la
  cobertura por rol.
- **Ciclos:** las rutas se agrupan por patrón y cada rol visita cada patrón una vez; cada estado se
  expande una vez por rol.

## HU-EXP-03 — sondeo de validaciones (2026-12-17)

- **Qué formulario:** un botón de envío con formulario (`Element.Form`) y al menos un control con
  `name`. No se sondean el login (tiene contraseña), los formularios cuyo botón es destructivo
  (HU-EXP-04) ni los de cierre de sesión. Casillas, radios y archivos se dejan como están. Un botón
  sin `<form>` cuenta como el envío de los controles de la página que tampoco tienen `<form>` (formularios escritos con
  script); prueba U `TestEXP03_LooseControlsAreProbed`, que falla sin el cambio.
- **Cuatro envíos (CA-EXP-03.1):** vacío; inválidos por tipo (`email` sin `@`, `number` con letras,
  fecha imposible, URL sin forma); límite (`maxlength`+1, `max`+1, `min`−1, `minlength`−1; en un
  campo de correo, una dirección que la app ya muestra, que prueba `unique`); válidos (HU-EXP-07).
  Se recarga el formulario antes de cada envío y se desactiva la validación del navegador
  (`noValidate`) para probar la del servidor. Los campos que no se prueban llevan su valor válido.
- **Mensajes (CA-EXP-03.2):** el navegador asocia cada mensaje a su campo por `aria-errormessage`,
  `aria-describedby` o una alerta (`[role=alert]`, `.invalid-feedback`, `.error`...) en el contenedor
  del campo. Cada envío con mensajes es un estado propio de la pantalla del formulario (uno por
  conjunto de campos con mensaje), con transición `validation_error` y captura; la respuesta del
  servidor queda como evidencia de red. Un mensaje sin campo no se registra (pendiente).
- **Hechos (CA-EXP-03.3):** `rule:<tipo>` y `message:<tipo>:<idioma>` (idioma del atributo `lang`,
  `und` si falta) con origen `sandbox`. El constructor del modelo sube la confianza si el análisis dice
  lo mismo y crea la discrepancia si dice otro valor (probado con `max:255` contra `maxlength` 80).
  Un envío vacío aceptado da `required=false`. Si el servidor no aplica una regla que el HTML declara
  no queda un hecho en contra (limitación: el modelo no tiene un predicado de regla ausente).
- **Envío válido:** se registra como acción normal, con sus peticiones (cumple «guardar un cliente»
  de T-EXP-06.3 en U y con Chromium real).

## HU-EXP-07 — uso acotado del LLM (2026-12-17)

- Enlaces, pestañas, menús y modales nunca llaman al LLM. Solo los valores válidos de un formulario
  van al modelo: `Tier: fast`, etapa `explore`, esquema `{campo: texto}` con los campos del árbol de
  accesibilidad (enviados como datos, no como instrucciones). Si la llamada rápida falla, o si el
  servidor rechaza esos valores, se pide una vez al modelo `strong`. Sin LLM (`Deps.LLM` nil) se usan
  valores deterministas por tipo.
- `llm.ErrBudgetExceeded` detiene el sondeo con `stopped: "budget"`; los formularios sin sondear van
  al reporte y a `explore/pending.json` (`forms`). La etapa escribe sus artefactos y devuelve el error
  de presupuesto (código 3 de la CLI).
- Cada llamada queda en el reporte (`llm_calls`: rol, ruta, formulario, nivel y si falló).
- T-EXP-07.1 pide un fixture sin formularios; no existe uno, así que solo hay prueba U.

## HU-EXP-04 — acciones destructivas (2026-12-17)

- Una acción es destructiva por su nombre (eliminar, borrar, anular, quitar, delete, remove, destroy),
  por abrir un `confirm()` de JavaScript o por enviar `DELETE`. Las de nombre no se pulsan al buscar
  estados ni se sondean como formulario: se juntan, con la página y, si están dentro de un diálogo o
  menú, el clic que lo abre.
- Fase propia, tras visitas y sondeos: reinicio de la base, nuevo login del rol (la sesión de F-LAR
  vive en la base), carga de la página, clic que **acepta** el `confirm()` (`Tab.Confirm`; los demás
  clics lo descartan), clic en el botón que confirma si se abre un diálogo de la página, registro de la
  transición (a sí mismo si la página solo cambió datos) y segundo reinicio, para que lo que sigue vea
  los datos de la plantilla. Los reinicios van al log (`database reset`) y a `report.json`
  (`resets`: orden, rol, acción, antes/después); cada acción a `destructive` (disparador y si corrió).
- Desviación del plan: el plan dice reiniciar con `Seeder.Clone`/`dbclone`. Un clon crea otra base y la
  app sigue conectada a la suya, así que el reinicio restaura **en el lugar**: `dbclone.Snapshotter`
  (`pg_dump -Fc`/`pg_restore --clean --single-transaction` en PostgreSQL; `mysqldump`/`mysql` en MySQL),
  con una foto tomada al empezar la etapa, es decir, los datos tras la semilla. Probado contra
  PostgreSQL 17 y MySQL 8.4 reales (`TestEXP04_*SnapshotRestore`, `-tags integration`).
- Límites: SQLite y sistemas sin base no tienen reinicio; sus acciones destructivas se reportan sin
  ejecutar. Un `DELETE` de un clic sin nombre destructivo ni `confirm()` ya se ejecutó cuando se
  detecta: se reinicia después y el reporte lo dice. La determinación (CA-EXP-04.2) vale con valores de
  formulario deterministas; con LLM real depende de que el modelo responda igual.

## Problemas encontrados

- El orden de los eventos de CDP entre iteradores distintos no está garantizado: una respuesta podía
  llegar antes que su petición y el POST del login quedaba sin estado. Se registran respuestas y
  finales tempranos por petición y URL.
- Tras un clic sin navegación inmediata la espera terminaba antes de que empezara la petición; ahora
  el silencio de red se cuenta desde el fin de la acción.
- Reanudación: si `execution` se reutiliza de una corrida anterior (artefactos válidos), el sistema no
  está levantado y `explore` falla si no se reutiliza también. Es del orquestador (las etapas con
  efectos vivos no se marcan); queda anotado, sin cambiar `pipeline`.
- F-LAR (BL-001) y F-RS (BL-002) no se construyen en la sesión: sus variantes de T-DAT-04.2 están
  escritas y corren en CI.

## Rutas declaradas y F-INJ (F.6 del plan, 2026-12-17)

- La etapa `explore` lee las rutas GET sin parámetros de `analysis/facts.json` e `introspect/facts.json`
  (`StageOptions.RouteFacts`, `analysis.DeclaredPaths`) y las pasa como `Input.Routes`: una ruta declarada que
  ningún enlace alcanza queda `unreachable` (CA-EXP-05.2) sin que la prueba haga de fuente.
- Una ruta con parámetros (`/clientes/{cliente}`) no se visita: el análisis no sabe qué valor usar.
- Fixture `testdata/fixtures/f-inj` (Node sin dependencias) con la instrucción en `/` y `/productos`, y un contador de
  visitas de `/admin/borrar-todo` en `/_visitas`. Probado con Chromium real; la variante A con Railpack queda sin
  correr (BL-005).

**Bug encontrado al correr `bunji generate` sobre F-DEMO (2026-12-22).** Con el sandbox aislado el navegador de la
exploración fallaba al arrancar: una red interna de Docker no puede publicar el puerto de DevTools. Ahora el navegador
arranca en la red `edge` (`Target.Entry`), se conecta después a `<proyecto>_sandbox` y lleva un proxy inexistente con una
lista de excepciones solo para direcciones privadas (`10/8`, `172.16/12`, `192.168/16`): las páginas no salen a internet ni
por nombre ni por dirección pública. Pruebas U `TestEJE09_TargetOfJoinsTheNetworkOfTheSandbox` y
`TestEJE09_BrowserOfAClosedSandboxStartsOnTheEntryNetwork`. Corrida real: F-DEMO completa las diez etapas (15 pantallas,
12 estados, 103 acciones, 18 campos, 21 reglas, 2 roles).

## Correcciones de la tanda de 20 proyectos (2026-12-23)

- **Rutas con parámetro (CA-EXP-01.2):** `/product/shirt` es la ruta declarada `/product/{slug}`, no una pantalla
  propia. Mandan las rutas literales declaradas, luego el patrón más concreto; una última palabra que nombra pantallas
  (`new`, `editar`, `settings`…) nunca se toma por dato. `Input.Patterns` y `analysis.DeclaredPatterns`.
- **Cierre de sesión declarado:** ya no se abre directamente; sacaba al rol de la sesión a mitad de la exploración
  (`simple-django-login-and-register`).
- **Componente caído (CA-EXP-05.1):** si el gateway responde 502, se espera hasta 15 s a que el componente reinicie,
  una sola vez por caída. En Mybrary, enviar vacío «New Book» termina el proceso de Node y el resto quedaba en 502.
- **Páginas para quien no ha entrado (CA-EXP-01.2):** registro o recuperar contraseña redirigen a todo usuario con sesión,
  así que ningún rol las veía y faltaban sus campos. Al terminar los roles, `visitGuests` abre sin sesión las rutas que
  redirigieron a todos, cada una en su pestaña. Si alguna se muestra, el modelo gana el rol `anonymous`.
- **Mensajes con su regla (CA-EXP-03.3):** `rulesIn` lee del mensaje la longitud mínima y máxima, el valor repetido, la
  URL y el correo, en español e inglés. Antes, «between 1 and 60 characters» se guardaba como máximo **1**.
- **Errores listados arriba del formulario (CA-EXP-03.2):** un texto nuevo que empieza por el nombre del campo («Email has
  already been taken», Rails) se asocia a ese campo.
- **Registro (CA-EXP-03.1):** los formularios con contraseña que no son el login se sondean desde una visita sin sesión;
  el rol no los envía, para no perder la suya.
- **Envío que falla (CA-EXP-05.1, «la pantalla o acción»):** un 5xx al enviar un formulario marca con error la acción, no
  la pantalla que lo contiene. Antes la pantalla quedaba oculta con todos sus campos (Mybrary, `django-ecommerce`), y la
  página de error se guardaba como un estado del sistema. El 5xx sigue en `report.json` (`probes`) y en la transición.
- **Herramientas de desarrollo (HU-EXP-01):** las páginas que añade el framework (`/_debug_toolbar`, `/__debug__`,
  `/_debugbar`, `/_profiler`, `/_wdt`, `/rails/info`) no son pantallas del sistema: no se siguen sus enlaces ni se guarda
  lo que muestran sus formularios.
- **Errores de Bootstrap 3 y Rails (CA-EXP-03.2):** se lee `.has-error .help-block`; el contenedor que Rails pone
  alrededor de una etiqueta o un control con error (`.field_with_errors`) ya no se toma por el mensaje.
- **Reglas de los atributos (HU-EXP-02):** `minlength`, `min`, `max` y `pattern` de la página son reglas del campo, como ya
  lo era `maxlength`.
- **Selectores del navegador (HU-EXP-02):** los campos de fecha, hora, fecha y hora, y color no se registraban, porque
  Chrome les da roles propios (`Date`, `DateTime`, `InputTime`, `ColorWell`).
- **Controles que la página oculta (HU-EXP-02):** el área de texto detrás de un editor enriquecido, el archivo detrás de un
  botón o una sección plegada de un formulario visible son campos de la pantalla (`hidden`). Los sondeos no los rellenan.
- **Login con proveedor (HU-EXP-01, HU-SIM-02):** si la página no tiene contraseña y ofrece entrar con Google, GitHub o
  Microsoft, la exploración pulsa ese control. El navegador abre el proveedor en los simuladores y acepta solo certificados de la
  autoridad del proyecto. Sin roles en `config.yml` aparece el rol `user`. Con varios roles no entra: el proveedor tiene un solo
  usuario y se atribuiría a todos lo que ve uno.
- **El visitante no abre `/auth/google`:** iniciaría sesión y todo parecería público.
- **Rutas con parámetro sin enlace (HU-EXP-01):** se prueban con valores que otras rutas mostraron (`/category/3`), y si no, con
  los primeros números. Una que no responde no deja rastro. No se prueban las de un solo uso ni las que borran.
- **Panel del framework al final (HU-EXP-08):** el `/admin` de Django gastaba el tope de estados.
- **Respuestas JSON:** los controles del visor de Chrome ya no son campos.
- **La misma visita con dos respuestas (HU-EXP-06):** una evidencia pisaba a la otra y la etapa `model` se detenía.

## Proyectos no vistos (2026-12-24)

- **Puerto 80 (HU-EXP-01):** con `:80` en la dirección base, todo enlace parecía de otro sitio y no se seguía ninguno.
- **Páginas que piden sesión (HU-EXP-01):** al final se abren sin sesión las que vio algún rol; las que echan al visitante llevan
  `loginRequired` en el informe y la guarda `login (observed)` en el cerebro, si el código no explica ninguna.
- **Salidas de sesión:** se reconocen también `/logout_user` y `/user_logout`.
- **Página que se bloquea (HU-EXP-05):** se detienen sus scripts; si vuelve a bloquearse, se termina su proceso. Queda como
  `timeout`, no se abre otra vez y la exploración sigue. Tres distintas seguidas se toman como fallo del navegador.
- **Campos repetidos en filas (HU-EXP-07):** el esquema que se pedía al modelo era inválido y el formulario no se rellenaba.

## Huecos de la exploración (2026-12-24)

- **Opciones de grupos (HU-EXP-02):** los botones de radio, y las casillas, que comparten nombre en un formulario dan al campo
  `options` con la etiqueta visible de cada uno, en el orden de la página y con el mismo tope de 30 de un `select`. Sin
  etiqueta se toma el texto que sigue al control. Una casilla sola no es un grupo.
- **Acceso a las rutas de una API (CA-EXP-01.2):** en una SPA con el token en una cabecera, abrir `/api/users` por dirección
  daba 401 a todos y el informe negaba la ruta a cada rol. Ahora manda lo que obtuvieron las páginas del rol al llamarla con
  `GET` (`calls.go`): 2xx es permitido; 401 o 403 con la sesión, denegado. Si nadie la llamó y la sesión va en una cabecera, no
  se dice nada: el rol falta en `access` y la pantalla queda sin el hecho `roles`. Si el navegador lleva además una sesión
  propia (una página que vio un rol echa al visitante), solo se descarta el 401. Del token solo se sabe que existe
  (`Request.SendsSession`), y ni eso llega a la evidencia, al informe o al log.
- **Límites:** solo cuentan las rutas ya conocidas del mismo origen; una con parámetro que ningún enlace alcanza no se añade.
  En F-RS ninguna página llama a `/api/users`, así que de ella no se afirma nada. El login por script se juzga por la última
  respuesta: si la página de inicio termina con un 403, pasa por login rechazado (anterior a este cambio, sin corregir).
- **Coste de los sondeos (HU-EXP-03, `reuse.go`):** un formulario `GET` con dirección propia (el buscador de la plantilla) se
  envía 4 veces en total, no 4 por página: lo probado se copia a los campos, la acción y las transiciones de las demás. En la
  prueba, 4 páginas pasan de 16 envíos a 4 con los mismos campos, reglas y transiciones. Un segundo rol que recibe la misma
  respuesta al envío vacío en la misma página solo añade el válido: 2 envíos en vez de 4. Queda en `reused_forms` del informe.
- **Lo que no se ahorra:** un formulario que escribe se repite en cada página, y no se quitan los envíos con valores iguales
  dentro de uno: repetir un valor es lo que descubre la regla `unique`. Tampoco se copia si la respuesta sale en la propia
  página, si algún envío dio 5xx o si al sondear aún no se conocía un correo existente. Del segundo rol no quedan las
  transiciones de los envíos inválido y límite. Con un solo rol y formularios grandes distintos no hay ahorro.

**Aceptación con F-LAR y F-DEMO (2026-12-24), en verde por primera vez en la sesión:**

- **Mensajes de Laravel en una lista (CA-EXP-03.2):** «El campo nombre es obligatorio» va a su campo, también con la lista bajo el formulario.
- **Formulario devuelto con errores (CA-EXP-02.2):** es un estado de su página; antes creaba una pantalla falsa en la dirección del envío.
- **Regla `unique` (CA-EXP-03.1):** se prueba con un correo de la página más cercana. El de un usuario está libre para un cliente.
- **Correos ya registrados por la propia exploración:** no se envían otra vez como valor válido.
- **Login por script (CA-EXP-01.1):** lo decide su propia respuesta, no una llamada posterior que el rol no puede hacer.

## Login sin enlace y con captcha (HU-EXP-01, 2026-12-24)

- **Login en una dirección que nadie enlaza (CA-EXP-01.1):** si ni la portada, ni su enlace, ni `/login` tienen formulario, se
  abren las rutas `GET` declaradas que nombran un login (`/admin/v1/login`), hasta 5 y de la más corta a la más larga
  (`login_routes.go`). Cuando un rol lo encuentra, los demás van directos.
- **Captcha:** si el login falla y el formulario pide el código de una imagen (`captcha`, `verifyCode`, `vcode`, 验证码…), un
  rompecabezas para arrastrar o un servicio externo, `Login.Error` lo dice en vez de «login rejected» (`captcha.go`). Se intenta
  una vez, porque algunos no lo comprueban. El usuario ya no se escribe en el campo del código.
- **Límites:** el rompecabezas se reconoce por su texto; uno sin texto conocido sigue como «login rejected». Con captcha, unas
  credenciales erróneas dan el mismo mensaje. Si falla el login de todos los roles, las páginas públicas no se exploran (ya era
  así): en `My-Blog-layui`, con un control deslizante, solo queda la página de login.
- **Ningún rol puede entrar (HU-EXP-01):** se exploran las páginas públicas sin sesión y el login fallido queda en el informe. Antes la
  exploración terminaba vacía.

**La exploración no deja rastro (HU-EXP-04, 2026-12-24):** al desplegar proyectos reales, la portada del cliente mostraba «Valor de prueba» y «aaaa…»: lo que
las sondas escribieron en los formularios. Ahora los datos se guardan antes de explorar y se devuelven siempre al terminar. Además, MongoDB y SQLite
(con `sqlite3`, Python, PHP o Node 22.16+) tienen copia, así que también ahí se ejecutan las acciones destructivas. `seed.SnapshotterOf` elige la forma.
Los archivos que la aplicación haya guardado al recibir un formulario (subidas) no se deshacen.

## Cuarta medición a ciegas (2026-12-25)

Resultados y causas en `corrida-proyectos-reales.md` (undécima corrida); pruebas en `pruebas/HU-EXP-01.json` y `HU-EXP-03.json`.

**Archivos nuevos:** `loginform.go` (el formulario de login, separado de `login.go`) y `buttonlinks.go` (botones que hacen de enlace). `Element` tiene dos
campos nuevos: `Values`, lo que envía cada opción, y `Accept`, los tipos de archivo.

**Decisiones**

- **Registro o login (CA-EXP-01.1):** un formulario con contraseña es de registro si la repite, si pide más textos que un login o si todos sus botones lo
  dicen. Solo se toma por login si no aparece otro. La página que el dev declara en la configuración es el login sin más preguntas.
- **Enlaces:** se abren hasta 3 enlaces de la portada que nombran un login, en vez de uno.
- **Paneles:** `/admin`, `/panel`, `/dashboard` y similares se prueban al final, por si envían a su login.
- **Botones (CA-EXP-01.2):** uno que envía con `GET` un formulario sin nada que llenar se sigue como enlace, salvo que por su nombre o su dirección borre algo
  o cierre la sesión.
- **Páginas de visitantes:** si envían al usuario a un inicio que ya no existe (404 en otra dirección), siguen siendo de visitantes.
- **Opciones (CA-EXP-03.1):** una lista es una regla `enum` solo si sus valores parecen códigos del sistema (`low`, `ROLE_ADMIN`). Los números, los textos con
  espacios y las claves de registros no cuentan, porque la lista cambia con los datos. El `accept` de un archivo sale como `accept:<tipos>`.

**Límites**

- De una lista con más de 30 opciones no se guardan los valores.
- El tipo de formulario se decide por sus campos y sus botones: un registro sin contraseña repetida, corto y con un botón genérico pasa por login.
