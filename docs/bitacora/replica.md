# Módulo `replica` y `cmd/bunji-replica` (paso 4 del MVP reducido)

Servidor de réplica: proxy inverso a la aplicación levantada, inyección del widget y de los
indicadores de demostración en cada página HTML, preguntas al agente por POST con respuestas SSE y
acceso con token revocable (ADR-027). Historias HU-REP-07, HU-REP-08 y HU-REP-10 (D-12); parte de
HU-AGE-10 (CSP). HU-REP-01 a 06, 09 y 11 quedan fuera del MVP reducido.

**Una sola sesión compartida (MVP reducido):** todos los clientes usan la misma aplicación en
ejecución y los mismos datos; no hay contenedor ni base clonada por sesión, ni reinicio, ni selector
de rol. Aquí «sesión» es la cookie firmada por la que se canjea un token; revocar el token cierra
esas sesiones. El cliente inicia sesión en la app con su propio login (ADR-012 queda para HU-REP-01).

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-REP-07.1 | A | pasa (5 pantallas de F-DEMO) | `TestReplicaFDemo/T-REP-07.1 and T-REP-08.1…` (+ U `TestREP07_1_BannerOnEveryPage`) |
| T-REP-07.2 | A | diferida (D-04: F-EXT necesita simuladores, HU-SIM fuera del MVP) | U `TestREP07_2_SimulatedOrUnavailableIntegrations`; A extra con host simulado en `TestReplicaFDemo` |
| T-REP-07.3 | A | pasa | `TestReplicaFDemo/T-REP-07.3…` (+ U `TestREP07_3_ScreenNotice`) |
| T-REP-08.1 | A | pasa en F-DEMO; F-RS no ejecutable (BL-002) | `TestReplicaFDemo/…T-REP-08.1…` (+ U `TestREP08_1_WidgetInjectedInHTML`) |
| T-REP-08.2 | A | pasa (mismos errores de consola: ninguno) | `TestReplicaFDemo/T-REP-08.2…` |
| T-REP-08.3 | A | pasa | `TestReplicaFDemo/T-REP-08.3…` |
| T-REP-10.1 | I | pasa | `TestREP10_1_NoTokenOrFakeTokenIs403` |
| T-REP-10.2 | I | pasa | `TestREP10_2_RevokedTokenIs403AndClosesSessions` |
| T-REP-10.3 | I | pasa (10 de 15 aceptadas, 5 con 429) | `TestREP10_3_RateLimitPerToken` |
| T-REP-10.4 | I | pasa | `TestREP10_4_BasicAuth` |
| T-AGE-10.2 | U | pasa | `TestAGE10_2_WidgetResourceHasRestrictiveCSP` |

- Extra I: `TestREP08_WebSocketPassesThrough` (upgrade y eco por el proxy), `TestREP08_UpgradeWithoutSessionIs403`,
  `TestREP08_UpstreamDownIs502`, `TestREP10_TokenIsExchangedForCookie`, `TestREP10_BasicAuthNeedsPassword`.
- Extra U: `TestREP08_InsertWithoutHead`, `TestAGE_AskStreamsEvents`, `TestReplicaConfig`,
  `TestReplicaSchemaMatchesPublished`, `TestReplicaLocales`; en `cmd/bunji-replica`:
  `TestTokenCommands`, `TestServeWithoutKey` (sin key: réplica con widget y agente «no disponible»),
  `TestServeRejectsBadInput`.
- A de punta a punta (`TestReplicaFDemo`, `//go:build acceptance`): `bunji generate --keep-running`
  sobre F-DEMO, modelo guardado y editado como lo haría `review`, réplica con token y LLM simulado,
  Chromium abre el enlace, entra por el login de la app, ve indicador y widget, pregunta «¿cómo creo
  un cliente?» y el paso resalta «Nuevo cliente»; al final se borran contenedores e imágenes. Pasa con
  el Chromium local y con el navegador en contenedor (como en CI); unos 13 s con las imágenes en caché.
- Suites: `go test ./...` en verde; `-tags integration` y `-tags integration,acceptance` en verde salvo
  las pruebas de F-LAR y F-RS ya registradas (BL-001, BL-002: `TestEJE02_*`, `TestEJE05_*`, `TestEJE06_*`,
  `TestDAT02_*`, `TestDAT04_1/3`, `TestDAT04_2_LoginThroughUIFLar/FRs`). `golangci-lint` sin incidencias
  sin tags y con `integration`, `acceptance`, `integration,acceptance` y `eval`; archtest en verde.
- JSON: `pruebas/HU-REP-07.json`, `HU-REP-08.json`, `HU-REP-10.json`.

## Paquetes y archivos

- `internal/replica/`: `doc.go`, `replica.go` (`Server`, `New`, `Serve`, rutas), `config.go` y
  `config.schema.json` (configuración del despliegue), `access.go` (tokens y sesiones en SQLite),
  `guard.go` (autenticación básica, cookie firmada, límite de tasa), `proxy.go` (proxy inverso),
  `inject.go` (inyección en HTML), `indicators.go` (banner, avisos de pantalla e integraciones),
  `ask.go` (POST con SSE), `assets.go` (widget embebido con CSP), `pages.go` (páginas de error),
  `locales.go` y `locales/{es,en}.yaml` (textos), `assets/widget.{js,css}` (generados); pruebas U,
  `*_integration_test.go` y `*acceptance*_test.go`.
- `cmd/bunji-replica/`: `doc.go`, `main.go` (Cobra), `serve.go` (conexión de dependencias),
  `token.go` (`token create|list|revoke`), `main_test.go`.
- `schemas/replica.schema.json`: esquema de la configuración del despliegue (sin secretos).
- `internal/cli`: flag `generate --keep-running` (`GenerateRequest.KeepRunning`) y su texto; prueba
  `TestGenerateKeepRunningFlag`.

## API exportada

- `New(ctx, Options{Upstream, Config, Model, Password}, Deps{Agent, Access, Translator, Clock, Logger}) (*Server, error)`;
  `(*Server).Handler()`; `Serve(ctx, *http.Server, listen)` con apagado ordenado.
- `OpenAccess(ctx, path, Clock) (*Access, error)`; `Access.CreateToken` (devuelve el secreto una vez;
  se guarda su SHA-256), `RevokeToken` (cierra sus sesiones), `Tokens`, `Exchange` (token → sesión),
  `Check` (sesión vigente; con token revocado cierra sus sesiones y da `ErrRevoked`), `OpenSessions`,
  `CookieKey`, `Close`. Tipos `Token`, `Session`, `Clock`, `SystemClock`.
- `LoadConfig(path)`, `ParseConfig(data)`: YAML validado con JSON Schema; `Config{Version, Language,
  PublicURL, StateDB, Role, Access, LLM}`, `AccessCfg{RequestsPerMinute, Burst, CookieSecure, BasicAuth}`,
  `BasicAuthCfg{User, PasswordEnv}`, `LLMCfg{Provider, Model, FastModel, BaseURL, APIKeyEnv}`; `Default*`.
- `Locales()`: textos es/en para `internal/i18n`. Constantes `PathPrefix`, `EnterPath`, `CookieName`,
  `WidgetJSPath`, `WidgetCSSPath`, `AskPath`. Errores `ErrInvalidConfig`, `ErrInvalidOptions`,
  `ErrInvalidToken`, `ErrRevoked`, `ErrNoSession`. Interfaz `Translator`.
- CLI: `bunji-replica serve --model <dir> --upstream <url> --listen <addr> --config <replica.yml>`;
  `bunji-replica token create [--name] | list | revoke <id> --config <replica.yml>`.

## Integraciones

- `agent`: `Agent.Ask` detrás de `POST /__bunji/api/ask`; `MatchScreen` para los avisos de pantalla.
- `model`: `Store.Load` del modelo (`--model`); pantallas con visibilidad y mensaje del dev,
  integraciones simuladas o no disponibles.
- `llm`: `llm.New` con la configuración del despliegue; la key solo desde la variable `api_key_env`.
  Sin la variable el servidor arranca con `agent.Unavailable` y lo registra en el log.
- `i18n` (`internal/i18n`) y `telemetry` (logger que enmascara secretos).
- `web/widget`: bundle embebido con `go:embed`.
- `cli`/`execution` solo en pruebas (A de punta a punta); archtest confirma que el ejecutable no
  depende de ellos.
- `go.mod`: `modernc.org/sqlite v1.60.1` (2026-09-29), `golang.org/x/time v0.16.0` (2026-08-19),
  `github.com/evanw/esbuild v0.28.2` (2026-08-08).

## Decisiones (dentro del margen de la especificación)

- Enlace: `/__bunji/enter?token=<secreto>&next=/ruta` → cookie `bunji_session` (ID de sesión +
  HMAC-SHA256, HttpOnly, SameSite=Lax, `Secure` configurable) y 303 a `next` (solo rutas locales). La
  clave de firma se genera al primer uso y se guarda en la misma base SQLite.
- Orden de control en cada petición: autenticación básica (401) → sesión de un token válido (403) →
  límite por token (429). El canje del enlace cuenta para el límite. El widget y la API también están
  protegidos. La cookie de la réplica y su `Authorization` no llegan a la app.
- Límite con `rate.Limiter` por token medido con el reloj inyectado: `requests_per_minute` (600 por
  defecto) y `burst` (igual por defecto).
- Proxy: `httputil.ReverseProxy` con `Rewrite` (`SetURL`, `X-Forwarded-*`), `Accept-Encoding: identity`
  y decodificación de gzip si llega igual; `Location` absoluta hacia la app se vuelve ruta local;
  WebSocket pasa por el soporte propio del proxy. Error de la app → 502 con página traducida.
- Inyección en toda respuesta `text/html` con cuerpo (también 4xx, que son pantallas): `<link>` del CSS,
  configuración de la página como JSON inerte (`<script type="application/json">`) y `<script defer>`,
  antes de `</head>`, si no tras `<body>`, si no al inicio. Páginas de más de 16 MiB pasan sin cambios.
- CSP solo en los recursos propios (`/__bunji/*`): `default-src 'none'; script-src 'self'; …`. No se
  agrega CSP a las páginas de la app para no alterar su funcionamiento (CA-REP-08.2).
- Indicadores: banner permanente; aviso de pantalla con advertencia o en desarrollo (etiqueta y mensaje
  del dev); avisos de integraciones del modelo con `simulated` o sin `available`, mostrados al usarlas.
- `generate --keep-running` deja el sistema arriba e imprime su URL y el comando para detenerlo.

## Problemas

- **Textos del servidor fuera de `i18n/`:** archtest no permite que `cmd/bunji-replica` dependa del
  paquete raíz `i18n` (solo cuenta `internal/<módulo>`), así que los textos de réplica, widget y agente
  están en `internal/replica/locales/` y se cargan con `internal/i18n`; `TestReplicaLocales` verifica
  claves y verbos iguales en es y en. Para unificarlos haría falta permitir el paquete raíz `i18n` en
  la regla de dependencias (cambio en archtest, fuera de esta tarea). Pendiente de registrar como
  bloqueo en `bloqueos.md`.
- T-REP-07.2 queda diferida (F-EXT y simuladores fuera del MVP reducido).
- Chromium comparte cookies entre puertos del mismo host: en la A la sesión de la app abierta por la
  réplica también vale contra la app directa; la prueba lo tiene en cuenta.

## Sesiones por enlace y Docker restringido (HU-REP-01..06, HU-REP-11), 2026-12-17

### Qué se hizo

- `internal/replica/session.go`, `session_store.go`, `session_http.go`, `assets/session.js`: gestor de
  sesiones (una por cookie de la réplica), cola con lugar en la fila cuando se llega al máximo
  (`max_sessions`), cierre por inactividad con reloj inyectado (10 min por defecto), reinicio, cambio de
  rol, tiempos de preparación en SQLite (`app_sessions.prepare_ms`, -1 mientras no está lista) y página de
  carga que consulta `/__bunji/session/status`.
- `session_docker.go`, `docker.go`: backend real. Por sesión: clon de la base (`dbclone`, nombre `s_…`)
  y contenedor de la app (`bunji-s-<hash>g<n>`) con `cap_drop ALL`, `no-new-privileges`, límites de CPU,
  memoria y PIDs, en la red interna del sistema (`<proyecto>_sandbox`), sin puertos publicados.
- `login.go`: inicio de sesión por formulario HTML (con token CSRF) del usuario de prueba del rol; las
  cookies de la app se entregan al navegador. Si falla, la sesión sigue sin login y se registra.
- `dockerguard.go` y `bunji-replica docker-guard`: la réplica nunca ve el socket. Cadena:
  réplica → `bunji-docker-guard` (lista de rutas por método; revisa y **reescribe** el cuerpo de creación,
  así un campo no revisado no llega a Docker) → `bunji-socket-proxy` (wollomatic/socket-proxy fijado por
  digest, mismo filtro por expresiones, único servicio con el socket montado en solo lectura) → Docker.
- `internal/pack/session.go`, `internal/cli/sessions.go`: el paquete agrega guardia, socket-proxy,
  `session.json` y el perfil `bunji-template` al servicio web (no arranca solo; es la plantilla de
  sesiones). `bunji deploy` define `BUNJI_PROJECT` y `BUNJI_DOCKER_GID`.
- Widget: botón «Reiniciar la demostración» y selector «Ver como» (si hay más de un rol).
- gVisor: con `gvisor: true` la réplica exige `runsc`; si no existe, el despliegue se detiene con mensaje.

### Decisiones

- Sesiones por enlace solo cuando el sistema tiene un componente web y no tiene gateway; si no, se
  mantiene la sesión compartida del MVP reducido.
- La plantilla de la base se hace al arrancar `serve`, tras comprobar por TCP que el motor responde
  (el servidor temporal del init de Postgres solo escucha por socket).
- La guardia arranca y detiene por nombre (prefijo `bunji-s-`), no por ID.
- Los contenedores de sesión no los gestiona Compose: la réplica limpia los suyos al arrancar. Un
  `docker compose down` con sesiones vivas puede fallar al quitar la red; hay que cerrarlas antes.

### Pruebas

- U (`internal/replica`): TestREP01_*, TestREP02_*, TestREP03_*, TestREP04_*, TestREP05_*, TestREP06_*,
  TestREP10_2_RevokedTokenClosesItsSessions, TestREP11_* (guardia).
- I con Docker real (`internal/pack`, `-tags integration`): TestREP_SessionsWithDocker (dos visitantes
  aislados en datos y archivos, rol por defecto con sesión iniciada, contenedor endurecido, sin salida a
  internet, guardia con 403, socket-proxy sin puertos e inalcanzable, reinicio que borra el clon) y
  TestREP11_3_GVisorMissingStopsTheDeployment. Sistema sintético: F-LAR no se construye (BL-001).
- Sin verificar: pruebas A con Chromium y F-LAR (BL-001, BL-005), gVisor con `runsc` instalado (aquí
  solo hay runc), denegación de la ruta de administrador al cambiar de rol (depende de F-LAR), inicio de
  sesión de apps que no usan formulario HTML (SPA con JS).

## Inicio de sesión externo dentro de la réplica (HU-REP-09), 2026-12-17

### Qué se hizo

- `internal/replica/oauth.go`: `oauth.json` del paquete (proveedor, hosts reales, rutas del navegador y
  su destino en el simulador). Las respuestas de la app con `Location` hacia un host del catálogo se
  reescriben a `/__bunji/oauth/<proveedor>/...` en el dominio de la réplica; esa ruta es un proxy inverso
  al simulador de login (`--oauth-upstream`). `redirect_uri` se reescribe al dominio público y las
  redirecciones del simulador se mantienen bajo `/__bunji/oauth/<proveedor>`.
- `cmd/bunji-replica`: opción `--oauth-upstream` (exige `--package`; lee `oauth.json`).
- `internal/pack/oauth.go`, `compose.go`, `pack.go`: si el sistema incluye el servicio `oidc`, el paquete
  escribe `oauth.json` desde el catálogo y la réplica recibe `--oauth-upstream http://oidc:8080` y las
  redes del simulador.

### Decisiones

- Solo los proveedores del catálogo cuyas rutas van al simulador de login (google, github, microsoft,
  OIDC genérico); los demás simuladores no pasan por esta ruta.
- Ruta de catálogo no declarada → 404 en la réplica, nunca se reenvía al proveedor real.

### Pruebas

- U: TestREP09_1_*, TestREP09_2_*, TestREP09_ReadOAuth (`internal/replica`), TestREP09_Package*,
  TestREP09_OAuthFile* (`internal/pack`), TestREP09_OAuthUpstreamOption (`cmd/bunji-replica`).
- Sin correr: T-REP-09.1 y 09.2 (A con F-OAU, BL-005).
- Sin cubrir: el backend de la app que canjea el código contra URLs del proveedor fijas en el código (el
  paquete no lleva el proxy/DNS de simuladores); solo funciona si la app toma el emisor de variables como
  `OIDC_ISSUER`. Sin verificar si mock-oauth2-server acepta el `redirect_uri` reescrito al canjear el token.

## Ganchos SQL en las sesiones (HU-REP-02, 2026-12-24)

- Una aplicación con la dirección de su base escrita en el código llega ahora a la base de **su** sesión: la imagen de
  la sesión trae el gancho (ver `pack.md`) y `sessionEnv` reescribe `BUNJI_SQL_URL` hacia el clon, como cualquier otra
  URL que termina en el nombre de la plantilla. No hizo falta cambiar la réplica ni el guardia: el contenedor sigue sin
  montajes.
- Prueba U: `TestREP02_1_TheHookPointsToTheDatabaseOfTheSession`. Prueba I (en `internal/pack`):
  `TestREP02_1_HardcodedDatabaseAddressPerSession`, dos sesiones que escriben y solo ven lo suyo.

**Direcciones de la aplicación (HU-REP-08, `host.go`, 2026-12-24):** la aplicación ve siempre el host con el que se exploró, `127.0.0.1` (D-18), también en
el login de la sesión. Así no la rechazan `ALLOWED_HOSTS` de Django ni `config.hosts` de Rails. Las direcciones que escribe con ese host en HTML, JSON,
JavaScript y CSS salen con `public_url`. Antes un enlace de F-LAR llevaba al nombre interno de su contenedor.

**Sesiones huérfanas (HU-REP-06, `session_sweep.go`):** al arrancar, la réplica retira las sesiones que dejó el proceso anterior en su red.

## Un MongoDB por sesión (HU-REP-02, 2026-12-24)

- Cada sesión arranca **otro servidor `mongod` dentro del contenedor de MongoDB** del despliegue, con su carpeta y su puerto (desde 27100), y carga ahí
  la plantilla del paquete (`internal/dbclone/mongo.go`). Al reiniciar o cerrar la sesión se detiene y se borra.
- **Por qué no una base por sesión, como en SQL:** muchas aplicaciones escriben el nombre de la base en el código (`client.db('shop')`). Con un solo
  servidor, esa base la verían todos los visitantes.
- `session_mongo.go` cambia el servidor en todas las variables con una dirección `mongodb://` (también `BUNJI_MONGO_URI`, que usa el gancho) y conserva el
  nombre de la base. También cambia las variables de MongoDB que solo tienen el puerto.
- **Costo medido:** unos 95 MB de memoria y menos de 1 s por sesión, con datos pequeños.
- **Límites:** si se reinicia el contenedor de MongoDB, las sesiones abiertas pierden su base y hay que reiniciarlas. Una aplicación que recibe el host en
  una variable y escribe el puerto 27017 en su código llega al servidor común, no al de su sesión.
- Pruebas: `TestREP02_1_EachSessionHasItsOwnMongoDB` (U), `TestDAT05_2_MongoClones` (I) y, en `internal/pack`, `TestREP02_1_MongoDBPerSession` (I).
