# Bunji — resumen completo del proyecto

Fecha de corte: 2026-12-25. Rama de trabajo: `claude/beautiful-wozniak-5stryr`.
Este documento junta en un solo lugar qué es Bunji, cómo está organizado el repositorio, qué está hecho y qué falta. No sustituye a la
especificación (`docs/spec/`, fuente de verdad) ni a la bitácora (`docs/bitacora/`); las resume.

**Estado en pocas líneas**

- H0 a H9 están en código: 96 de 96 historias. H10, la validación con proyectos reales y un LLM real, espera la API key (BL-006).
- Bunji ya recorre proyectos ajenos de Laravel, PHP, Flask, Django, Rails, Express, Spring y Go. El LLM de esas corridas es simulado.
- En la cuarta medición a ciegas (2026-12-25) terminaron 5 de 10 proyectos que nunca había visto; en la tercera, 1 de 10. Los fallos se
  corrigieron después, y todavía no hay otra medición a ciegas.
- Cinco proyectos se generaron, empaquetaron y desplegaron, con dos visitantes a la vez.
- Bloqueos abiertos: BL-003, BL-004, BL-006 y BL-018.

---

## 1. Qué es Bunji

Bunji analiza el repositorio de un sistema web, lo ejecuta en contenedores con datos ficticios, lo explora con un navegador y
construye un **modelo del sistema** (pantallas, campos, acciones, roles, reglas, con evidencia). Con ese modelo sirve una
**réplica navegable** del sistema real y un **agente** que guía al cliente final dentro de ella (explica, resalta elementos,
se abstiene cuando no sabe).

Son dos programas en Go:

| Programa | Dónde corre | Para qué |
| --- | --- | --- |
| `bunji` (CLI) | máquina del dev | analiza, levanta, explora, revisa, empaqueta |
| `bunji-replica` | servidor del cliente | sirve la réplica, el widget y el agente |

Cadena de etapas de `bunji generate`:

```
ingest → analysis → simulators → execution → introspect-boot → seed → introspect → regen → explore → model → review → brain
```

Después, por comando: `bunji review` (decisiones del dev), `bunji package` y `bunji deploy`. La etapa `brain` escribe el cerebro del
sistema en `brain/brain.bto`: un mapa portable de pantallas, campos, reglas y permisos (`docs/bitacora/brain.md`). Es un objetivo de
`docs/vision.md` que el dueño pidió adelantar.

El resto de la visión posterior al MVP (mapa del sistema como formato estándar, pruebas generadas, LLM propio y pequeño,
reportes con datos reales) está en `docs/vision.md` y **no** forma parte del alcance actual.

---

## 2. Cómo está organizado el trabajo (hitos, historias y pruebas)

- **Hito (H0–H10):** etapa de entrega que agrupa historias de varios módulos. Un hito termina solo si todas sus pruebas y la
  suite completa están en verde (`docs/spec/09-plan-de-entrega.md`).
- **Historia (HU-`MÓDULO`-NN):** unidad de trabajo de un módulo, por ejemplo `HU-SIM-01`. Cada una tiene criterios de
  aceptación numerados (`CA-SIM-01.1`) y cada criterio tiene su prueba (`T-SIM-01.1`). Una historia = un commit.
- **Una historia pertenece a un hito, pero un módulo se reparte entre hitos** (p. ej. HU-ANA-02 va en H6 aunque el resto de
  análisis está en H4).
- **Tipos de prueba:** U (unitaria, `go test ./...`), I (integración, `-tags integration`, requiere Docker), A (aceptación,
  `-tags integration,acceptance`, Docker + navegador), E (evaluación con LLM real, `-tags eval`, nunca en CI).
- **Alcance vigente (D-14):** el MVP es el plan completo H1–H10.
- **CI suspendido (D-15):** la suite se corre en local. Desde el 2026-12-24 la sesión en la nube construye proyectos de Laravel, Spring y
  los demás; lo que su red impida se corre en una máquina con red normal.

### Tabla de hitos

| Hito | Contenido | Historias | Estado hoy |
| --- | --- | --- | --- |
| H0 | Prototipo P1 | — | **Cerrado** (D-13): peliculas y realworld 2/2 |
| H1 | Fundaciones y transversales | ORQ-01..04, LLM-01..05, OBS-01..03, CLI-05, CLI-06 | **Hecho** |
| H2 | Entrada del proyecto | CLI-01..04, ING-01..04 | **Hecho** |
| H3 | Modelo del sistema | MOD-01..05 | **Hecho** (T-MOD-05.2 solo en U) |
| H4 | Análisis estático | ANA-01, 03..06 | **Casi**: T-ANA-06.1 parcial (BL-004) |
| H5 | Ejecución, datos, simuladores | EJE-01..09, DAT-01..05, SIM-01..05 | **Código completo**; quedan I de F-LAR sin registrar |
| H6 | Exploración y análisis en ejecución | ANA-02, EXP-01..09 | **Código completo**; quedan A sin registrar |
| H7 | Revisión y empaquetado | REV-01..05, EMP-01..05 | **Código completo**; cinco proyectos desplegados; A con F-LAR sin registrar |
| H8 | Réplica y agente | REP-01..11, AGE-01..10 | **Código completo**; varias A sin correr; las E necesitan la API key |
| H9 | Regeneración | REG-01..04 | **Código completo**; U en verde, A con F-LAR sin correr |
| H10 | Validación con proyectos reales | — | **Bloqueado** por la API key (BL-006) |

Posteriores al MVP: HU-EMP-06 (servicio hospedado) y HU-LLM-06 (caché de prompts).

### Avance en cifras

- **Historias MVP en código: 96 de 96** (HU-ANA-06 con un detalle abierto, BL-004).
- **Pruebas registradas** en `docs/bitacora/pruebas/`: 98 archivos, 378 entradas; 281 dicen «pasa». Entre las demás hay 29 «sin correr»,
  15 «no ejecutable en la sesión», 12 «no ejecutada», 12 que solo corrieron en U y 9 diferidas por D-04.
- **Ese registro va por detrás:** varias entradas de F-LAR y F-RS citan BL-001, BL-002 o BL-005, que ya no impiden construir. Hay que correrlas y
  actualizarlas. `explore.md` ya anota una pasada de aceptación en verde con F-LAR y F-DEMO (2026-12-24).
- **Código:** unas 65 000 líneas de Go fuera de las pruebas y 410 archivos de prueba. El 2026-12-25 `go test ./...` pasa y `golangci-lint` da 0
  incidencias.

| Módulo | Estado |
| --- | --- |
| ORQ, LLM, OBS, ING, MOD | completos |
| CLI | `generate`, `status`, `cost`, `adapters`, `review`, `package`, `deploy` hechos; **`init` es stub** |
| ANA | completo salvo T-ANA-06.1 (rutas de F-UNK, BL-004) |
| EJE, DAT, SIM | completos |
| EXP | EXP-01..09 hechas |
| REV, EMP | hechos; imágenes solo por `.tar` (sin registro) |
| REP, AGE | hechos (11 y 10); E sin correr; REP-11.3/11.4 y REP-04.2 parciales |
| REG | hecho; A con F-LAR sin correr |

---

## 3. Estructura del repositorio

```
Camtidev/  (módulo Go: github.com/camtordev/bunji)
├── CLAUDE.md                     reglas no negociables, comandos, bitácora, commits
├── go.mod / go.sum
├── .golangci.yml                 lint (golangci-lint v2.15.0)
├── .claude/skills/               skills del agente (caveman, tdd, seguridad, etc.)
│
├── cmd/
│   ├── bunji/                    CLI (Cobra): generate, status, cost, adapters, review, package, deploy; `init` es stub
│   ├── bunji-replica/            servidor: serve, token create|list|revoke
│   └── bunji-sim/                simuladores dentro de la red del sandbox (DNS + proxy); su imagen la construye bunji
│
├── internal/
│   ├── archtest/                 prueba automática de reglas de dependencia y límite de 500 líneas
│   ├── cli/ (+clitest)           comandos, códigos de salida, cableado de generate/status/cost
│   ├── config/                   .bunji/config.yml (esquema, límites, secretos como advertencia)
│   ├── ingest/ (+ingesttest)     copia aislada (git archive), clave de análisis, submódulos/LFS
│   ├── analysis/
│   │   ├── stack/                detección de stack (reglas en adapters/stack)
│   │   ├── openapi/              lectura de OpenAPI
│   │   ├── treesitter/           consultas tree-sitter (php, java, js, ts, tsx)
│   │   ├── adapter/              adaptadores por framework, carpeta del usuario
│   │   ├── introspect/           rutas y reglas pedidas a la aplicación en marcha (ANA-02)
│   │   ├── mount/                prefijos de rutas montadas en otro archivo
│   │   ├── ginguard/ springcode/ controles de Gin y de Spring; reglas a mano y constantes de Java
│   │   ├── phpcheck/ jscheck/    reglas a mano de PHP sin framework y de Express
│   │   ├── codefile/             lectura de archivos y evidencia por línea
│   │   └── llmextract/           extractor LLM de lo que las reglas no cubren
│   ├── execution/
│   │   ├── cascade/              compose → Railpack → agente de reparación → flujo asistido
│   │   ├── recipe/               receta reproducible (recipe.yml)
│   │   ├── sandbox/              render de compose, gateway Caddy, aislamiento, barrido, Scheduler
│   │   └── executiontest/        ajustes solo para pruebas (proxy de build en la nube)
│   ├── seed/ (+synth, documents, sqldump)  seeders, usuarios por rol, datos sintéticos SQL y MongoDB, archivos `.sql`
│   ├── dbclone/                  plantilla y clonación de BD (PostgreSQL, MySQL, SQLite, MongoDB)
│   ├── simulators/
│   │   ├── ca/ catalog/ dns/ proxy/   autoridad propia, catálogo YAML, DNS, proxy HTTP/HTTPS por SNI
│   │   └── mail/ otp/ sms/            cliente Mailpit, TOTP RFC 6238, SMS capturados
│   ├── explore/
│   │   ├── chrome/ (+chrometest)     driver chromedp (headless-shell por digest)
│   │   ├── exploretest/              sitio falso para pruebas U
│   │   └── (states, probe, fill, destructive, routes, report…)  estados, sondeo de validaciones, LLM acotado, destructivas
│   ├── model/ (+modeltest)       modelo del sistema: hechos con evidencia, reconciliación, consultas, JSON canónico
│   ├── brain/                    cerebro del sistema en `.bto` (visión, adelantado)
│   ├── review/                   decisiones de revisión, modelo publicado, comando review (REV)
│   ├── pack/                     paquete versionado, compose del despliegue, sesiones con Docker restringido, deploy (EMP, REP-11)
│   ├── manifest/                 manifiesto del paquete (compartido, D-01)
│   ├── regen/                    cambios entre versiones, regeneración incremental, reporte (REG)
│   ├── replica/ (+assets, locales)   proxy inverso, widget, tokens SQLite, SSE, sesiones por enlace, límites, OAuth, guardia Docker
│   ├── agent/                    agente explicador (herramientas = consultas del modelo)
│   ├── llm/ (+llmtest)           pasarela LLM (Anthropic, compatible OpenAI), proveedor simulado
│   ├── pipeline/ (+pipelinetest) orquestador, artefactos, manifiestos, reanudación, run.json
│   ├── telemetry/ (+telemetrytest) logs con enmascarado, consumo, costo, alertas
│   └── i18n/                     cargador de traducciones
│
├── i18n/                         traducciones es/en de la CLI
├── adapters/                     reglas declarativas: laravel, react, spring, stack, introspection (+embed.go)
├── simulators/                   catálogo YAML: payments, paypal, maps, qr-bank, twilio, s3, google, microsoft, github
├── schemas/                      config, recipe, status, cost, generate, review, replica, simulator, adapters, model/
├── web/widget/                   widget Preact (go generate con esbuild)
├── testdata/fixtures/            f-2fa, f-cmp, f-demo, f-ext, f-inc, f-inj, f-lar, f-oau, f-rs, f-split, f-unk
└── docs/
    ├── spec/                     especificación (24 archivos, fuente de verdad)
    ├── plan-de-implementacion.md plan paso a paso H2–H10 (1283 líneas)
    ├── estado-del-proyecto.md    estado del 2026-11-01 y preparación del entorno
    ├── cerebros/                 formato `.bto`, cerebros de las corridas, inventarios y comparador
    ├── vision.md                 objetivos posteriores al MVP
    ├── resumen-completo.md       este archivo
    ├── codigo-completo.md        volcado de todos los archivos versionados
    └── bitacora/                 README (estado por hito), bloqueos.md, un .md por módulo, pruebas/<HU>.json, h0-p1.md
```

Todavía **no existe** `ee/` (código de la versión empresarial, ADR-002; no es del MVP).

### Reglas de dependencia (las verifica `internal/archtest`)

- `cmd/bunji-replica` solo depende de `replica`, `agent`, `model`, `llm`, `telemetry`, `config`, `dbclone`, `manifest`, `i18n`;
  nunca de `seed` ni `pack`.
- Nada fuera de `ee/` importa `ee/`.
- `model` no importa ningún otro módulo de dominio.
- `dbclone`, `manifest` e `i18n` no importan módulos de dominio (salvo `manifest` → `model`).

### Reglas de código

Archivos ≤ 500 líneas (también `_test.go`, `.ts`, `.tsx`, `.yaml`); funciones ≤ 60 líneas y ≤ 40 sentencias; ciclomática ≤ 15,
cognitiva ≤ 20, anidamiento ≤ 4, líneas ≤ 120; sin `//nolint`; sin `util`/`common`/`helpers`; errores con `%w`; sin `panic`,
estado global ni `init()`; `slog` inyectado; todo lo exportado documentado. Código y commits en inglés; documentación en español.

### Dependencias fijadas (todas dentro del stack)

cobra, yaml v3, testify, jsonschema/v6, anthropic-sdk-go, openai-go/v3, chromedp + cdproto, modernc.org/sqlite,
golang.org/x/time, esbuild, go-tree-sitter (+ php, java, javascript, typescript), gofakeit/v7 v7.18.2, miekg/dns.
`goproxy` **no** se usó: el proxy transparente se hizo con `crypto/tls` y `net/http`. Widget (npm): preact, driver.js,
markdown-it, dompurify. Railpack CLI 0.43.0.

---

## 4. Qué hay construido, por módulo

### Transversales (H1)
- **Orquestador (`pipeline`):** etapas con artefactos, manifiestos, orden, reanudación y `run.json`. Una etapa que no necesita el sistema en
  marcha se declara `pipeline.Standalone` (REG-01).
- **Pasarela LLM (`llm`):** adaptadores Anthropic y compatible OpenAI, salida validada contra esquema, presupuesto por etapa
  (`ErrBudgetExceeded` → código de salida 3), errores del proveedor, proveedor simulado `llmtest`. `llm.model` (potente) y
  `llm.fast_model` (barato, D-03).
- **Telemetría (`telemetry`):** logs sin secretos, registro y consulta de consumo, alertas.

### CLI, ingesta, configuración (H1–H2)
- Comandos `generate`, `status`, `cost`, `adapters`, `review`, `package`, `deploy`; códigos de salida; idioma es/en de los mensajes.
- Repo remoto y proyecto local, `config.yml` con esquema, copia aislada con `git archive`, submódulos y LFS, identidad,
  limpieza y límites.
- La copia incluye los archivos de ejemplo del entorno: `.env.example`, `.env.sample`, `.env.dist` y `.env.template` (D-20).
- **Falta:** el comando `init`.

### Análisis (H4)
- Detección de stack, OpenAPI, tree-sitter con adaptadores para Laravel, Spring y React, extractor LLM, reglas extensibles
  (`bunji adapters`, carpeta del usuario).
- **Introspección (ANA-02):** la aplicación en marcha dice sus rutas, permisos y reglas en Laravel, Rails, Django, Flask y Express, y sus rutas en Gin.
- **Lectura del código como un todo:** prefijos de rutas montadas en otro archivo, controles de Gin y Spring Security, y reglas que el código comprueba a mano en
  Java, PHP sin framework, Express, Flask y Django.
- **Falta:** la extracción de rutas de F-UNK (BL-004: Ruby).

### Ejecución (H5)
- Cascada compose → Railpack → agente de reparación → flujo asistido con preguntas tipadas; receta reproducible con hash de
  lockfiles; entorno y salud (APP_KEY Laravel, salud sin 5xx); procesos en segundo plano con planificador y reloj inyectado;
  gateway Caddy de mismo origen.
- **Aislamiento (EJE-09):** red `sandbox` con `internal: true`, solo el gateway publica puerto en `127.0.0.1`, límites por
  contenedor (1024 MB, 2 CPU, 512 procesos por defecto), etiquetas `bunji.run` y `Sweep` de ejecuciones huérfanas.
- **Proyectos de otra época (EJE-02):** la cascada elige las versiones de Node, Ruby, Python, Java y PHP según el proyecto y su fecha, y
  MySQL 5.7 o PostgreSQL 11 si la aplicación no funciona con los actuales. PHP sin framework y Laravel anterior a 8 van sobre Apache.
- Docker se usa por CLI (`docker compose`, `docker buildx`), no con el cliente Go.

### Datos ficticios (H5)
- Esquema real (migración tipada, `schema.json`), seeders y factories, usuarios por rol.
- **Sintéticos (`seed/synth`):** rellena solo las tablas que los seeders dejaron vacías, con semilla fija por proyecto; valida
  llaves foráneas, únicos y checks, rompe ciclos; el LLM solo mapea columnas no reconocidas (`column-mapping.json`).
- **Otros orígenes:** archivos `.sql` del proyecto, tablas de Flask-SQLAlchemy, modelos de Mongoose, y usuarios de prueba en filas generadas si no hay
  un comando que los cree.
- **`dbclone`:** PostgreSQL (template DB), MySQL (dump/restore), SQLite (copia de archivo) y MongoDB (un servidor por sesión); lo usa la réplica.

### Simuladores (H5)
- **Autoridad propia por proyecto** (`<workspace>/ca`, 0600, nunca se instala en la máquina del dev) y `TrustFor(lenguaje)`.
- **DNS** (`miekg/dns`) que responde con la IP del proxy a todo host externo y reenvía los internos al resolvedor de Docker.
- **Proxy** HTTP (por `Host`) y HTTPS (por SNI, certificado al vuelo); responde desde un catálogo YAML con plantillas
  (`param`, `seq`, `json`), captura peticiones, reenvía con `ReverseProxy.Rewrite`; host sin simulador → 502 JSON y entrada
  "sin simulador" en `log.jsonl`.
- **Catálogo:** payments (Stripe), paypal, maps, qr-bank, twilio, s3 (adobe/s3mock), google, microsoft, github
  (mock-oauth2-server con banner de simulación).
- **Correo** por Mailpit, **TOTP** RFC 6238, **SMS** capturados de Twilio.

### Exploración (H6)
- Recorrido por rol, fallos técnicos, evidencia (capturas, hash en `evidence-index.json`), contenido de la app como dato
  (F-INJ). Driver chromedp con `chromedp/headless-shell` por digest.
- **Estados (EXP-02):** abre modales, pestañas, menús y desplegables como estados, con huella de pantalla y granularidad.
- **Sondeo de validaciones (EXP-03):** prueba valores inválidos y registra mensajes reales; **LLM acotado (EXP-07):** llena
  formularios con el modelo rápido bajo presupuesto.
- **Destructivas (EXP-04):** ejecuta acciones destructivas entre reinicios de la base. **Límites (EXP-08):** reporte de
  pendientes en `explore/pending.json`. **Rutas declaradas (EXP-05):** desde el análisis.
- **Login (EXP-01):** por formulario, por script, con un proveedor simulado, en una dirección que nadie enlaza o tras la entrada de un panel. Un captcha
  se nombra en el error. Si nadie puede entrar, se exploran las páginas públicas.
- **Fallos (EXP-05):** no ocultan una pantalla los recursos externos inalcanzables (D-17), un error de JavaScript común a toda la aplicación (D-19) ni lo que
  falla solo a algunos roles (D-21).
- **Sin rastro (EXP-04):** los datos se guardan antes de explorar y se devuelven al terminar, también en MongoDB y SQLite.

### Revisión y empaquetado (H7)
- **`internal/review` (REV-01..05):** decisiones del dev en `review.yml`, pendientes, **modelo publicado** (sin pantallas
  ocultas ni código fuente), comando `bunji review`, esquema `schemas/review.schema.json`.
- **`internal/pack` + `internal/manifest` (EMP-01..05):** paquete versionado, manifiesto, compose de despliegue, imagen de la
  réplica, comandos `bunji package` y `bunji deploy`. Imágenes solo por `.tar`, sin registro. Incluye los simuladores, los datos de MongoDB y los
  archivos que la aplicación escribió. Hay que empaquetar con la ejecución encendida (`--keep-running`).

### Modelo del sistema (H3)
- Esquema versionado, hechos con evidencia, reconciliación, consultas para el agente, JSON canónico determinista; mezcla de
  versiones para regeneración.

### Réplica, agente y widget (H8)
- Proxy inverso con inyección del widget (también WebSocket), tokens SQLite con revocación, límite de tasa y autenticación
  básica opcional, indicadores de simulación.
- **Sesiones por enlace (REP-01..06):** base clonada por sesión con `dbclone`, aislamiento, reinicio, rol, máximo de sesiones,
  expiración por inactividad. **OAuth en la réplica (REP-09)** y **Docker restringido (REP-11)** con guardia propia.
- **Agente (AGE-01..10):** guía con resaltado y verificación, explica desde el modelo, veracidad, idioma de la pregunta, límites
  de uso, historial por sesión, pantallas ocultas, inyecciones, salida segura (markdown-it `html:false`, DOMPurify, CSP).
- **Uso (OBS-01):** almacén SQLite de consumo en el servidor.

### Regeneración (H9)
- `internal/regen` (REG-01..04): reutilización total sin cambios (`generate --force`), regeneración incremental de las
  pantallas afectadas, las decisiones de revisión sobreviven, reporte de cambios entre versiones.

---

## 5. Recorrido que funciona hoy

```bash
go build -o bunji ./cmd/bunji && go build -o bunji-replica ./cmd/bunji-replica
./bunji generate --path testdata/fixtures/f-demo --keep-running
./bunji-replica token create
./bunji-replica serve --model <dir del modelo> --upstream <url de la app>
```

`f-demo` (Node/Express CRM sintético) se ingiere, se ejecuta con Railpack, se siembra, se explora con chromedp, se guarda el
modelo y la réplica sirve el banner, el widget y un agente que responde "¿cómo creo un cliente?" con pasos y resaltado real
(prueba A `TestReplicaFDemo`).

**Con proyectos ajenos** (detalle, cifras y salvedades en `docs/bitacora/corrida-proyectos-reales.md`). El LLM es simulado: miden a Bunji, no a
un modelo.

| Medición | Resultado |
| --- | --- |
| 19 proyectos conocidos, ya corregidos (octava corrida; medias de los 17 con interfaz) | páginas 100 %, campos 97 %, reglas 93 %, permisos 97 % |
| Primera a ciegas, 5 proyectos | termina 1 |
| Segunda a ciegas, 5 proyectos | resultado útil en 1 |
| Tercera a ciegas, 10 proyectos | termina 1 |
| Cuarta a ciegas, 10 proyectos | terminan 5 |
| Sondeo de arranque, 20 proyectos | arrancan 6; tras corregir con ellos, 19 |

En las dos primeras a ciegas hubo hasta 3 y 5 reparaciones respondidas; en las dos últimas, ninguna ayuda. Por eso no se comparan todas entre sí.

**Generar, empaquetar, desplegar y entrar** funcionó con F-LAR, Mybrary, job-web-demo, Django-WebApp y CMMS. El asistente no se probó en esos
despliegues.

---

## 6. Fixtures

| Fixture | Estado | Uso |
| --- | --- | --- |
| f-demo | existe | demo del MVP (D-13) |
| f-cmp | existe | proyecto con compose propio |
| f-inc | existe | proyecto incompleto: flujo asistido |
| f-inj | existe | contenido con inyecciones (EXP-09, AGE-08) |
| f-lar | existe | Laravel (esqueleto v13.11.0 + app; `model.json` hecho a mano, D-04); se construye y completa el recorrido |
| f-rs | existe | Vite React + Spring Boot; se construye y completa el recorrido |
| f-split | existe | frontend y backend separados |
| f-unk | existe | Sinatra (Ruby), stack desconocido |
| F-OAU | existe (`f-oau/configurable`, `f-oau/fixed`) | login OAuth en sus dos variantes (A de SIM-02, REP-09) |
| F-2FA | existe | correo, SMS (Twilio) y TOTP (A de SIM-04) |
| F-EXT | existe | pago (Stripe), mapa (Google Maps) y un host sin simulador (SIM-05, REP-07.2) |
| F-NOS | en pruebas | esquema sin seeders, con FK, `unique` y `check` (T-DAT-03.x), definido en `internal/seed/synth` |
| F-SUB | en pruebas | repo con submódulo (T-ING-02.1), armado por `ingest/submodules_integration_test.go` |
| F-PRV | en pruebas | repo privado en un servidor git local con credenciales (T-CLI-02.3/02.5), `ingesttest.NewGitServer` |

---

## 7. Decisiones aprobadas por el dueño (cambian la spec)

| ID | Resumen |
| --- | --- |
| D-01 | Paquetes compartidos `dbclone`, `manifest`, `i18n`; `bunji-replica` puede depender de ellos |
| D-02 | Stack ampliado: `golang.org/x/time/rate`, `esbuild` |
| D-03 | `llm.model` y `llm.fast_model` |
| D-04 | Modelo de F-LAR hecho a mano; regla de pruebas diferidas (T-CLI-04.1, T-REV-02.2/02.3, T-MOD-05.2…) |
| D-05 | Bunji invoca `schedule:run` en cada tick del reloj controlable |
| D-06 | Hash de capturas en `evidence-index.json`, fuera del grafo canónico |
| D-07 | `.golangci.yml`; sección de reglas de código; P1 en `spikes/` |
| D-08 | H1–H4 en paralelo con P1; ejecución espera a P1 |
| D-09 | MVP reducido (**revocado por D-14**) |
| D-10 | Historias completas con todas sus pruebas; P1 con repos públicos |
| D-11 | P1 provisional con 2 proyectos habilita la ejecución |
| D-12 | HU-REP-10 (token) entra al MVP |
| D-13 | P1 cerrado con 2 de 2; demo = `f-demo` |
| D-14 | MVP = plan completo H1–H10 |
| D-15 | CI (GitHub Actions) retirado; suite en local |
| D-16 | El producto se llama Bunji (módulo, binarios, `.bunji/`, `BUNJI_*`) |
| D-17 | Los recursos de Internet que fallan en el sandbox se registran aparte y no dejan la pantalla «con errores» |
| D-18 | El navegador de la exploración entra por el gateway y abre la dirección del host |
| D-19 | Un error de JavaScript idéntico en más de la mitad de las páginas (mínimo 5) se informa una vez y no marca cada pantalla |
| D-20 | También se copian `.env.sample`, `.env.dist` y `.env.template` |
| D-21 | Una pantalla que algún rol ve bien no se oculta por lo que falla a otros |
| D-22 | Una pantalla que funciona y solo tiene un error de JavaScript o una petición fallida se muestra con advertencia |
| D-23 | Redis es un servicio más del sandbox cuando el proyecto lo declara |
| D-24 | Si falla el seeder del proyecto y nadie contesta, se sigue con datos propios y se avisa |

Registro completo, con los archivos de cada una: `docs/bitacora/README.md`.

---

## 8. Bloqueos y problemas abiertos

**Abiertos**

| ID | Descripción | Salida sugerida |
| --- | --- | --- |
| BL-003 | `bunji-replica` no puede usar el paquete raíz `i18n/` (textos duplicados en `internal/replica/locales`) | el dueño decide: ampliar D-01, mover el embed a `internal/i18n`, o mantener |
| BL-004 | F-UNK es Ruby y falta `tree-sitter-ruby` (dependencia fuera del stack) | autorizar la dependencia, crear otro fixture, o dejar T-ANA-06.1 parcial |
| BL-006 | Las pruebas E y H10 necesitan la API key del dueño | exportar la key y correr `go test -tags eval ./...` y H10 |

**Ya no impiden trabajar**

| ID | Qué pasó |
| --- | --- |
| BL-001, BL-002 | la sesión actual construye Laravel y Spring; faltan por correr pruebas I y A de F-LAR |
| BL-005 | desde el 2026-12-23 se construyen proyectos con Railpack en la sesión; `bloqueos.md` no tiene la nota de cierre |
| BL-007, BL-008 | resueltos con D-17 y D-18 |
| BL-009 | resuelto: `laragigs` se construye con PHP 8.2 |
| BL-010, BL-011, BL-012 | resueltos: el dueño autorizó corregir esas pruebas |
| BL-013, BL-014, BL-015, BL-016 | resueltos con D-19, D-20, D-21 y D-22 |
| BL-017 | resuelto con D-23 |
| BL-018 | abierto: T-EJE-01.2 no admite la base de datos del compose en la receta |

**Problemas del registro de la especificación** (`docs/spec/07-registro-de-problemas.md`): siguen como abiertos RP-09 (umbrales, se miden en H10), RP-15 a
RP-21 (hallazgos de P1), RP-22 (Laravel y Spring sin validar en P1) y RP-23 (Railpack exige el almacén de containerd). El trabajo del 23 al 25 de
diciembre tocó varios de ellos, pero el registro no se ha revisado.

---

## 9. Lista de lo que falta

### A. Medir y validar
1. **H10** con un LLM real: F-LAR y F-RS de punta a punta, los tres proyectos del dev y uno de código abierto. Fija los umbrales de RP-09.
2. **Pruebas E:** T-AGE-04.3, 06.1 y 08.1 a 08.3 (BL-006).
3. **Los diez de la cuarta medición, otra vez:** la bitácora describe los arreglos, pero no registra la repetición.
4. **Otra medición a ciegas** con proyectos nuevos, para saber cuánto mejoró.
5. **El asistente en un proyecto ajeno desplegado:** no se ha probado.

### B. Pruebas escritas que faltan por correr o registrar
1. Las I y A de F-LAR y F-RS que siguen como «sin correr» o «no ejecutable»: EJE-05 y 06, DAT-02 y 04, ANA-02, EXP-02 a 04, 07 y 08, REG-01 a 04,
   REV-01 a 04, EMP-02, 03 y 05, y MOD-05.2.
2. Las de sesiones, OAuth y agente con navegador: REP-09, AGE-02, 05, 06.2, 07 y 09, y OBS-01.2.
3. Las 9 diferidas por D-04: T-ORQ-01.1, 01.2, 02.1, 03.1 y 03.2; T-OBS-01.1; T-CLI-04.1; T-CLI-05.2; T-REP-07.2.
4. Comparar `testdata/fixtures/f-lar/model.json`, hecho a mano, con el modelo de la exploración real.

### C. Código y límites conocidos
1. **`bunji init`:** único stub. La especificación no define su comportamiento, e implementarlo exige cambiar `TestNotImplementedCommands`.
2. **Rutas de Ruby por análisis estático** (BL-004). Las de Rails se piden a la aplicación en marcha.
3. **Imágenes por registro:** hoy solo `.tar`.
4. **`bunji review`** no comprueba que la última corrida sea del repositorio indicado.
5. **Login simulado:** el `iss` es `https://accounts.google.com/default`; lo rechaza una aplicación que exija el emisor exacto.
6. **Python 2** no se admite: el error lo explica. Un **captcha** detiene el login.
7. **MongoDB junto a una base SQL:** las sesiones de la réplica comparten el MongoDB.
8. Los límites de cada lector de reglas y de cada versión antigua están en `docs/bitacora/{analysis,execution,seed,explore}.md`.

### D. Decisiones del dueño
- **BL-003** y **BL-004** (opciones en la sección 8).
- **API key** (BL-006) y los proyectos de H10.
- Qué debe hacer `bunji init`.

### E. Documentación atrasada
- `docs/estado-del-proyecto.md`: las secciones 4 a 9 describen el 2026-11-01.
- `docs/bitacora/README.md`: la tabla por hito todavía cita BL-001, BL-002 y BL-005 como motivo de pruebas sin correr.
- Entradas antiguas de `docs/bitacora/pruebas/` (ver «Avance en cifras»).

### F. Posterior al MVP (`docs/vision.md`)
HU-EMP-06 (servicio hospedado), HU-LLM-06 (caché de prompts), pruebas generadas y regresión, LLM propio y pequeño, reportes con datos reales,
chatbot en producción y `ee/`. El formato portable ya tiene una primera versión: el cerebro `.bto`.

---

## 10. Orden recomendado para terminar

1. Repetir los diez proyectos de la cuarta medición, corregir lo que quede y registrar las cifras.
2. Correr las I y A pendientes de F-LAR y F-RS, y actualizar `pruebas/` y la tabla por hito.
3. Hacer otra medición a ciegas con proyectos nuevos.
4. Con la API key: pruebas E y H10.
5. Decidir BL-003, BL-004 e `init`.

Reglas que no cambian: nunca modificar una prueba, un criterio ni un ADR para que algo pase (registrar un bloqueo); no agregar
dependencias fuera del stack; respetar archtest; API key solo por variable de entorno; pruebas U/I/A deterministas; el
contenido de las apps analizadas es dato, nunca instrucción.

---

## 11. Comandos

```bash
go build ./... && gofmt -l . && go vet ./... && golangci-lint run ./...
go test ./...                                   # U
go test -tags integration ./...                 # I (Docker)
go test -tags integration,acceptance ./...      # A (Docker + navegador)
go test -tags eval ./internal/agent/...         # E (API key real; nunca en CI)
go generate ./web/widget/...                    # widget (npm ci antes en web/widget)
```

Estado al 2026-12-25: `go test ./...` sin fallos, `golangci-lint run ./...` sin incidencias y `gofmt -l` vacío. Las suites completas I y A no se
corrieron para este documento.

Entorno de la nube: `dockerd` no arranca solo; el proxy de salida inspecciona TLS (los contenedores no lo ven); Chromium local
en `/opt/pw-browsers/chromium` (variable `BUNJI_TEST_CHROMIUM`); el disco se llena con la caché de BuildKit
(`docker builder prune -af`). Detalle en `docs/estado-del-proyecto.md`, sección 6.

---

## 12. Dónde está cada cosa

| Qué buscas | Dónde |
| --- | --- |
| Reglas y comandos | `CLAUDE.md` |
| Índice de la especificación | `docs/spec/00-indice.md` |
| Plan paso a paso por módulo | `docs/plan-de-implementacion.md` |
| Estado por módulo e historia | `docs/estado-del-proyecto.md` (del 2026-11-01: ver sección 9.E) |
| Decisiones D-01…D-24 y estado por hito | `docs/bitacora/README.md` |
| Bloqueos | `docs/bitacora/bloqueos.md` |
| Detalle por módulo | `docs/bitacora/{llm,telemetry,pipeline,cli,archtest,config,ingest,execution,seed,dbclone,simulators,explore,model,replica,agent,widget,analysis,review,pack,regen,brain}.md` |
| Corridas con proyectos reales y mediciones a ciegas | `docs/bitacora/corrida-proyectos-reales.md` |
| Resultado por prueba | `docs/bitacora/pruebas/<HU>.json` |
| P1 | `docs/bitacora/h0-p1.md` |
| Visión posterior al MVP | `docs/vision.md` |
