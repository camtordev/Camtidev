# Módulo `analysis`

Análisis estático del proyecto (HU-ANA-01, 03 a 06) e introspección de rutas en ejecución (HU-ANA-02).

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

# HU-ANA-02 · Introspección de rutas en ejecución

Pruebas: T-ANA-02.1, 02.2 y 02.3 son I y quedan **sin correr**: F-LAR y F-RS no se construyen en la sesión (BL-001,
BL-005). Se cubren con U usando un `Exec` falso, todas pasan. Detalle en `pruebas/HU-ANA-02.json`.

## Paquetes y archivos

- `adapter.Introspection` (`command`, `endpoint`, `parser`) en `adapter.yaml`; Laravel declara
  `php artisan route:list --json` con el parser `laravel-routes`.
- `internal/analysis/introspect`: `Introspector.Run` ejecuta el comando en el contenedor de cada componente cuyo
  framework lo declara (`Exec`, que cumple `*execution.System`), `ParseLaravelRoutes` lee la salida y cada ruta da
  hechos con origen `introspection`: `route` (controlador@método, sin espacio de nombres, como lo nombra el análisis
  estático), `route.name` y `route.middlewares` (lista separada por coma). La salida se guarda una ruta por línea en
  `evidence/introspection/<componente>-routes.json`; la evidencia de cada hecho es esa línea con su sha256.
- Etapa `introspect` (después de `seed`, antes de `explore`, solo si corrió el análisis): entradas `execution/system.json`
  y `recipe.yml`; salidas `introspect/facts.json`, `report.json` (origen, rutas y error por componente) y `evidence/`.
- `analysis.ToModel`: convierte los hechos `route:<MÉTODO> <uri>` en afirmaciones sobre pantallas. La URI se normaliza
  como la exploración (`/` inicial, cada parámetro `{x}` pasa a `{id}`); una ruta sin pantalla explorada crea una
  pantalla oculta (`hidden`) para que el dev decida en la revisión.
- La etapa `model` ahora suma `analysis/facts.json` e `introspect/facts.json` y copia la evidencia de la introspección.

## Decisiones

- Una entrada de `route:list` es una ruta: su método es el primero que no sea `HEAD` (`PUT|PATCH` queda `PUT`), para
  que el número de rutas del modelo coincida con la salida.
- Los middlewares de la introspección van en `route.middlewares` (lista) y no en `route.middleware` (uno por hecho del
  análisis estático), para no crear discrepancias falsas entre ambos orígenes.
- Fallo del comando o de su salida: advertencia en el log de la etapa, error en `report.json`, la etapa termina bien y
  quedan las rutas estáticas (CA-ANA-02.3).

## Limitaciones

- No hay parser de endpoints (`/actuator/mappings` de Spring): Spring queda con rutas estáticas, como pide T-ANA-02.2.
- Solo los hechos de rutas llegan al modelo; los demás hechos estáticos (campos, reglas) todavía no tienen entidad y se
  cuentan como omitidos en el log de la etapa `model`.
- Una pantalla creada solo por análisis o introspección queda con `tech_status: ok` porque el enum no tiene un valor de
  "no observada"; su visibilidad es `hidden`.

## Prefijos de rutas montados en otro archivo (HU-ANA-04, 2026-12-23)

Las corridas con proyectos reales mostraron rutas sin su prefijo: `/login` en vez de `/auth/login` (microblog, flasky,
bluelog), `/signup` en vez de `/accounts/signup` (simple-django), `/articles` en vez de `/api/articles` (realworld) o
`/` en vez de `/authors` (Mybrary). La exploración encontraba la ruta completa por los enlaces y la del código quedaba
como «inalcanzable»: pendientes falsos y pantallas repetidas.

- Paquete nuevo `internal/analysis/mount`: lee los montajes de forma determinista, sin LLM.
  - Django: `path`/`re_path`/`url` con `include('mod.urls')`, tuplas y `namespace`, anidados; el módulo más cercano gana.
  - Flask: `Blueprint(..., url_prefix=)`, `register_blueprint(bp, url_prefix=)` (manda sobre el propio), blueprints
    anidados, importaciones relativas y reexportaciones; el prefijo se busca por línea de decorador.
  - Express: `.use('/p', require('./x'))`, variables importadas (`require`, `import`, desestructuradas), cadenas
    `Router().use(...)`, routers del mismo archivo; resuelve `.js`, `.ts`, `.mjs`, `.cjs` e `index.*`.
- `analysis.WithMounts` reescribe los hechos de ruta cuyo archivo de evidencia está montado; un archivo montado con
  varios prefijos da un hecho por prefijo. Un archivo sin montaje no se toca. `facts.json` sale ya con la ruta completa,
  así que el modelo y las rutas declaradas de la exploración no cambian.
- No cubre: `include(variable)`, prefijos con sintaxis de regex, `register_blueprint` en bucles, Flask-RESTful,
  Fastify, Koa, NestJS ni Next.js.
- Pruebas U por framework (casos de microblog, flasky, bluelog, Mybrary y realworld), más una de la etapa completa.

## Introspección de Django y Flask (HU-ANA-02, 2026-12-23)

- `adapters/introspection/python.yaml`: comando que lista las rutas del framework en ejecución, incluidas las de las
  librerías instaladas (`allauth`), que no están en el repositorio. Con `django-ecommerce` lista 51 rutas; el código solo
  mostraba 11.
- No son adaptadores completos a propósito: un framework con adaptador cuenta como cubierto por reglas y deja de leerse
  con el LLM. `adapter.Introspections` los carga aparte y la CLI los suma solo a la etapa `introspect`.
- Parser nuevo `json-routes` (`ParseJSONRoutes`): lee la línea que empieza por `BUNJI_ROUTES`, así no estorba lo que
  la aplicación imprima al cargar. `Route.Guards` lleva los controles de acceso y sale como `route.middleware`.
- Del administrador de Django solo se lista la portada, no sus páginas por modelo.
- Rails y Express no tienen introspección todavía.

## Rutas y reglas pedidas al propio framework (2026-12-24)

- **Rails, Express y Gin (HU-ANA-02):** tienen introspección (`adapters/introspection/{rails,node,go}.yaml`), y Rails y Gin
  una regla de stack. Rails pregunta por sus rutas y por los `before_action` de cada acción. Express y Gin no tienen un
  comando que las liste: se arranca el programa otra vez, sin que escuche.
- **Etapa `introspect-boot`:** lo que arranca otra vez el programa corre antes de `seed`. Una aplicación puede vaciar o crear
  sus tablas al arrancar, y borraría los datos de prueba. La etapa `introspect` junta los hechos de las dos.
- **Django 1.x:** los permisos de las vistas de clase estaban una clausura más adentro.
- **Reglas del código (HU-ANA-03, HU-ANA-04):** antes se extraían y se perdían. `analysis.FieldClaims` las une a los campos
  que vio el navegador: por la ruta, por la acción del controlador, por el objeto del campo (`user[email]`) o, sin nada de eso,
  por los nombres de los campos cuando solo un formulario encaja. Si encajan dos, no elige.
- **Páginas que nadie abrió:** tienen los campos del formulario que el código dice que muestran. Siguen ocultas en la réplica.
- **Laravel:** se leen las reglas escritas en los controladores (`validate`, `Validator::make`), no solo los `FormRequest`.
- **Límites:** en Express no se sabe qué hace una función anónima; en Gin no se listan los permisos.

## Lo que faltaba en proyectos no vistos (2026-12-24)

- **Motor de la base (HU-ANA-01):** con los drivers de dos bases SQL en el proyecto, manda la configuración (`application.properties`,
  `.env.example`, `schema.prisma`). OnlineShop trae los de MySQL y PostgreSQL y arrancaba con la equivocada.
- **Servidor con React entre sus dependencias (HU-ANA-01):** si se inicia con `node`, es un backend de Express.
- **Archivos del navegador (HU-ANA-05):** lo que se sirve tal cual (`static`, `public`, `vendor`, `.min.js`) no se envía al modelo.
  En student-management eran 1 822 llamadas y 4,4 millones de tokens.
- **Spring (HU-ANA-03, HU-ANA-04):** prefijo de la clase, también con constantes de otras clases; `@Length`, `@Min` y `@Max`;
  métodos sin ruta propia; y el objeto que valida cada método (`@Valid`), que une sus reglas a la página.

## Controles y reglas que solo dice el código completo (HU-ANA-02, HU-ANA-04, 2026-12-24)

Un adaptador declarativo lee un archivo a la vez. Estos hechos necesitan varios, así que la etapa `analysis` los lee después
de resolver los prefijos (`internal/analysis/code.go`). Salen con origen `static` y con los predicados de siempre:
`route.middleware`, `rule:custom` (`equalTo:<campo>`) y `rule:unique`.

- **Gin** (`internal/analysis/ginguard`, con `go/ast`): sigue el arranque desde `main`, en orden y sin ejecutarlo. `Use` solo
  alcanza a las rutas que se registran después, y un grupo conserva sus controles al pasar a otra función o paquete.
  - Un middleware cuenta si su código detiene la petición (`Abort`) y responde 401, 403 o la página de inicio de sesión.
    Se evalúa con sus argumentos: `AuthMiddleware(true)` cuenta y `AuthMiddleware(false)` no.
  - Si el middleware es de una librería, su código no está en el proyecto y decide el nombre.
  - Reemplaza el límite anotado antes: los permisos de Gin ya se listan.
- **Spring Security** (`internal/analysis/springcode`): cadena de filtros antigua y nueva, y `@PreAuthorize`, `@Secured` y
  `@RolesAllowed` si la configuración los activa. Los controles se llaman `authenticated`, `role:X` y `authority:X`; varios
  que valen por igual van juntos (`role:A|B`).
- **Reglas a mano en Java** (mismo paquete): una contraseña comparada con su confirmación, y un valor que ya tiene otro
  registro (`findByEmail`, `existsByEmail`, `countByEmail`), solo si encontrarlo hace que el método rechace la petición.
- `internal/analysis/codefile`: lee los archivos y arma la evidencia de una línea.

Resultados contra el código real: 16 rutas protegidas en `golang-gin-realworld-example-app`; en OnlineShop, 26 rutas con
control, tres confirmaciones de contraseña y un email único; en F-RS, el email único de `Customer`.

Lo que no se afirma, por diseño: un `Use` dentro de un `if`, una ruta o un patrón calculados, una regla después de un patrón
que no se entiende, y las cadenas con `@Profile` o `@Conditional`.

Límites:

- En Gin no se leen las rutas registradas en un bucle sobre una tabla ni los controles escritos dentro del manejador.
- Un filtro propio (`OncePerRequestFilter`, como el de F-RS) no es Spring Security y no se lee. Tampoco la configuración en XML
  ni los `@PreAuthorize` de los servicios.
- No se sigue un valor que el controlador pasa suelto al servicio (`register(dto.getEmail())`): el servicio ve solo un texto.
- El cerebro une los controles por ruta sin mirar el método: `GET /api/articles`, que es pública, comparte pantalla con
  `POST /api/articles`, que no lo es.

**Reglas de Laravel pedidas a la aplicación (HU-ANA-04, 2026-12-24):** además de las rutas, `adapters/laravel/fields.php` evalúa en el
sandbox los arreglos de reglas de `rules()`, `$rules`, `validate` y `Validator::make`. Así se ven las que vienen de otra clase
(`...UserRules::email()`) o de un objeto (`Password::min(8)`), que no están como texto en ningún archivo. Lo que depende de una variable
se deja fuera.

**Campos por el destino de su formulario (HU-ANA-04, 2026-12-24):** cada campo recuerda a qué ruta lo envía su formulario (`sends_to`, con el
método de `_method`), y recibe las reglas que el código aplica en ella. Antes solo contaba la dirección de la página.

**Reglas a mano en Express (HU-ANA-03, 2026-12-25):** `internal/analysis/jscheck` (tree-sitter, JavaScript y TypeScript) va de cada
`router.post|put|patch` o `router.route().post` a sus manejadores, también en otro archivo, y lee lo que rechaza el formulario:
obligatorio, longitud, email, patrón, campo repetido y valor único. Sigue los argumentos hasta tres funciones del proyecto. El hecho
`route.form` recibe el prefijo de `app.use` con la misma tabla que las demás rutas.

- Una regla exige que la rama rechace: un error, un estado 400 o mayor, o volver a la misma página. Un valor único exige siempre un error.
- No se afirma lo que está dentro de otra condición, lo que viene después de otra forma de usar el formulario, ni dos reglas que se
  contradicen.
- **Passport:** una estrategia de `passport-local` se une por su nombre a las rutas que la usan. Sus dos campos son obligatorios porque la
  librería los pide antes de llamar a la función. Un valor que la misma función también necesita encontrar, como en un login, no es único.
- **Funciones que devuelven los errores** (objeto, lista, mensaje o `isValid`): cuentan solo si quien las llama rechaza el formulario por ellos.
- **Servicios que lanzan un error**, y campos dentro de un objeto: `req.body.user.email` es `email`, salvo que dos objetos tengan el mismo nombre.
- Límites: no lee los bucles sobre una lista de campos, los límites de un número, los patrones con la opción `i`, `passport.authenticate`
  guardada en una variable, ni las clases que reciben sus servicios en el constructor. Las cadenas de `express-validator` las lee la
  introspección.

## Detección de proyectos nunca vistos (HU-ANA-01, 2026-12-24)

Sale del estudio de 20 proyectos. Pruebas en `evidence_test.go` y `phpcode_test.go`.

- **Carpetas que no son la aplicación** (`vendored.go`): no se leen `bower_components`, `jspm_packages` ni `site-packages`. Un `bin/` u `out/` con el
  mismo manifiesto que su carpeta madre es una copia y sale entero, también como evidencia de la base. Un componente dentro de lo que un servidor
  entrega al navegador (`static`, `public`, `assets`, `wwwroot`…) se descarta, salvo un frontend con scripts propios que no sea una librería.
- **Los comentarios no son evidencia** (`comments.go`): XML, properties, YAML, TOML, Gradle, Java, JavaScript, PHP, Python, `requirements.txt` y Gemfile.
- **H2:** si la configuración elige `jdbc:h2`, el driver de otra base no cuenta. Lo de `src/test/` tampoco.
- **Puerto** (`ports.go`): `listen(8080)`, `app.set('port', …)`, `const port = …`, `run(port=…)` y `server.port` de `application.yml`, solo si el código
  no lee ninguna variable con PORT.
- **PHP sin `composer.json`** (`phpcode.go`): se reconoce por su primera página (`index.php`; `index.html` junto a PHP; si no hay índice, `home`, `main` o
  `login.php`). La base sale del código: `mysqli`, `mysql_connect`, `mysql:`, `pgsql:`, `sqlite:`.
- **Entorno de ejemplo:** `analysis.EnvExamples` lista los nombres admitidos. Los que empiezan por `.env.` no llegan a la copia (BL-014).

La detección de los 34 proyectos ya conocidos no cambió. Límites: se leen tres niveles de carpetas; un proyecto de PHP sin ninguna de esas páginas no se
detecta; una expresión regular de JavaScript con comillas puede dejar un comentario sin quitar en esa línea.

## Cuarta medición a ciegas (2026-12-25)

Resultados y causas en `corrida-proyectos-reales.md` (undécima corrida); pruebas en `pruebas/HU-ANA-01.json` a `HU-ANA-04.json`. Las reglas de Express
están más arriba, en «Reglas a mano en Express».

**Archivos nuevos**

| Archivo | Para qué | Exporta |
| --- | --- | --- |
| `phpcheck/` | reglas que las páginas PHP sin framework comprueban a mano | `Scan` |
| `jscheck/` | lo mismo en los manejadores de Express | `Scan` |
| `springcode/constants.go` | constantes de Java por `Clase.NOMBRE` | `Constants` |
| `text.go` | texto de un manifiesto en UTF-8 o UTF-16 | `DecodeText` |
| `resource.go` | modelo de datos que guarda una dirección (`POST /chats`, un `Chat`) | — |
| `adapters/introspection/python_checks.py` | reglas a mano de las vistas de Flask y Django | — |

`adapter.Introspection` tiene dos campos nuevos: `OldCommand`, que corre si `Command` falla, y `CommandFile`, un script en su propio archivo.

**Decisiones**

- **La duda no se afirma (CA-ANA-04.1).** Una comprobación es una regla solo si su bloque rechaza el formulario. Un bloque que además guarda, borra el
  error o da la bienvenida no rechaza. Dos reglas del mismo campo que se contradicen se descartan las dos.
- **PHP:** una página es un solo script, así que sus reglas son del formulario que recibe. La carpeta pública (`public`, `htdocs`, `www`…) no entra en la
  dirección. Se omite un obligatorio que la página solo pide cuando otro campo está lleno.
- **Python:** el script corre dentro de la aplicación, después de la parte común de `python.yaml`, y lee cada vista con `ast`.
- **Laravel:** sin salida JSON en `route:list`, un script da las mismas rutas. La regla `confirmed` llega también al campo `_confirmation`.
- **Rails:** el script funciona con Ruby 2.3, y entiende cómo Rails anterior a 5 guarda `only` y `except`.
- **Modelo por la dirección:** si dos modelos encajan con la misma dirección no se elige ninguno.

**Límites**

- PHP: no se siguen las funciones de otros archivos, salvo la lista de campos obligatorios que recibe un validador. Se descartan los patrones con
  opciones distintas de `u`.
- Python: solo cuenta lo que la vista lee de `request`; las funciones que ella llama no se siguen.
- `CommandFile` se lee de la carpeta del adaptador. Los límites de Express están en su sección.
