# Bunji — resumen completo del proyecto

Fecha de corte: 2026-12-17. Rama de trabajo: `claude/beautiful-wozniak-5stryr` (88 commits con este; incluye H0 a H9 en código).
Este documento junta en un solo lugar qué es Bunji, cómo está organizado el repositorio, qué está hecho, qué falta y qué se
planificó. No sustituye a la especificación (`docs/spec/`, fuente de verdad) ni al plan detallado
(`docs/plan-de-implementacion.md`); los resume y los pone al día hasta el cierre de H9 en código.

> **Novedades del 2026-12-23.** `bunji generate` escribe el cerebro del sistema en `<workspace>/brain/brain.bto`
> (`internal/brain`, ver `docs/bitacora/brain.md`). Se probó con cinco proyectos de código abierto y se arreglaron cinco
> bugs del producto (login por formulario, login con recursos de CDN, login enlazado desde una portada pública, únicos
> de PostgreSQL en los datos sintéticos y avisos de Compose); detalle en `docs/bitacora/corrida-proyectos-reales.md`.
> BL-007 y BL-008, abiertos ese día, quedaron resueltos con D-17 y D-18.

> **Novedades del 2026-12-24.** Con 19 proyectos conocidos, Bunji encuentra el 100 % de las páginas, el 97 % de los campos y el 93 % de las
> reglas. Con cinco proyectos no vistos y sin tocar Bunji terminó 1; con los fallos corregidos terminan 4, y el quinto es de Python 2.
> F-LAR y F-RS completan el recorrido en la sesión. Detalle en `docs/bitacora/corrida-proyectos-reales.md` (octava corrida).
> BL-009 resuelto; BL-010 abierto: dos pruebas esperan cosas opuestas.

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
ingest → analysis → execution → seed → explore → model → (review → package → deploy)
```

La visión posterior al MVP (mapa del sistema como formato estándar, pruebas generadas, LLM propio y pequeño, formato portable,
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
- **CI suspendido (D-15):** la suite se corre en local; lo que la nube no puede construir (BL-001, BL-002, BL-005) se corre en
  una máquina con red normal.

### Tabla de hitos

| Hito | Contenido | Historias | Estado hoy |
| --- | --- | --- | --- |
| H0 | Prototipo P1 | — | **Cerrado** (D-13): peliculas y realworld 2/2 |
| H1 | Fundaciones y transversales | ORQ-01..04, LLM-01..05, OBS-01..03, CLI-05, CLI-06 | **Hecho** |
| H2 | Entrada del proyecto | CLI-01..04, ING-01..04 | **Hecho** (en código; el cableado del LLM en `main` falta, ver sección 9) |
| H3 | Modelo del sistema | MOD-01..05 | **Hecho** (T-MOD-05.2 solo en U) |
| H4 | Análisis estático | ANA-01, 03..06 | **Casi**: T-ANA-06.1 parcial (BL-004) |
| H5 | Ejecución, datos, simuladores | EJE-01..09, DAT-01..05, SIM-01..05 | **Código completo**; I/A con Docker sin correr |
| H6 | Exploración y análisis en ejecución | ANA-02, EXP-01..09 | **Código completo**; I con Chromium en verde, A sin correr (BL-005) |
| H7 | Revisión y empaquetado | REV-01..05, EMP-01..05 | **Código completo**; I de EMP con sistema sintético en verde; con F-LAR sin correr |
| H8 | Réplica y agente | REP-01..11, AGE-01..10 | **Código completo**; sesiones con Docker real en U/I, A sin correr; E sin correr |
| H9 | Regeneración | REG-01..04 | **Código completo**; U en verde, A con F-LAR sin correr |
| H10 | Validación con proyectos reales | — | **Bloqueado** (API key, BL-006; BL-001/002) |

Posteriores al MVP: HU-EMP-06 (servicio hospedado) y HU-LLM-06 (caché de prompts).

### Avance en cifras

- **Historias MVP en código: 96 de 96** (HU-CLI-01 y HU-ANA-06 con detalles abiertos, ver sección 9).
- **Pruebas registradas** en `docs/bitacora/pruebas/*.json`: 97 archivos, 299 pruebas. 199 pasan, unas 27 pasan en U con
  la parte de Docker o navegador sin correr, ~29 «sin correr» (A con Railpack/F-LAR), 18 «no ejecutables en la sesión» (F-LAR/F-RS),
  12 «no ejecutadas» (I/A de revisión y empaquetado), 9 diferidas por D-04, 3 parciales, 1 bloqueada (E), 1 pendiente.
- **Docker en la sesión:** el demonio arranca con `nohup dockerd &`; sirven las I que no construyen con Railpack (BL-005).
- **Código:** ~38 400 líneas de Go de producción y 196 archivos de prueba. Suite `go test ./...` sin fallos (también con `-race`
  en `internal/replica`); `golangci-lint` con 0 incidencias con los tags `integration`, `acceptance` y `eval`.

| Módulo | Estado |
| --- | --- |
| ORQ, LLM, OBS, ING, MOD | completos |
| CLI | `generate`, `status`, `cost`, `adapters`, `review`, `package`, `deploy` hechos; **`init` es stub** |
| ANA | completo salvo T-ANA-06.1 (rutas de F-UNK, BL-004) |
| EJE, DAT, SIM | completos en motor; I/A con Docker sin correr; falta el contenedor/etapa de simuladores |
| EXP | EXP-01..09 hechas; A sin correr |
| REV, EMP | hechos; I/A con F-LAR sin correr; imágenes solo por `.tar` (sin registro) |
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
│   │   └── llmextract/           extractor LLM de lo que las reglas no cubren
│   ├── execution/
│   │   ├── cascade/              compose → Railpack → agente de reparación → flujo asistido
│   │   ├── recipe/               receta reproducible (recipe.yml)
│   │   ├── sandbox/              render de compose, gateway Caddy, aislamiento, barrido, Scheduler
│   │   └── executiontest/        ajustes solo para pruebas (proxy de build en la nube)
│   ├── seed/ (+synth)            seeders del proyecto, usuarios por rol, datos sintéticos
│   ├── dbclone/                  plantilla y clonación de BD (PostgreSQL, MySQL, SQLite)
│   ├── simulators/
│   │   ├── ca/ catalog/ dns/ proxy/   autoridad propia, catálogo YAML, DNS, proxy HTTP/HTTPS por SNI
│   │   └── mail/ otp/ sms/            cliente Mailpit, TOTP RFC 6238, SMS capturados
│   ├── explore/
│   │   ├── chrome/ (+chrometest)     driver chromedp (headless-shell por digest)
│   │   ├── exploretest/              sitio falso para pruebas U
│   │   └── (states, probe, fill, destructive, routes, report…)  estados, sondeo de validaciones, LLM acotado, destructivas
│   ├── model/ (+modeltest)       modelo del sistema: hechos con evidencia, reconciliación, consultas, JSON canónico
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
├── adapters/                     reglas declarativas: laravel, react, spring, stack (+embed.go)
├── simulators/                   catálogo YAML: payments, paypal, maps, qr-bank, twilio, s3, google, microsoft, github
├── schemas/                      config, recipe, status, cost, replica, simulator, adapters, model/
├── web/widget/                   widget Preact (go generate con esbuild)
├── testdata/fixtures/            f-demo, f-cmp, f-inc, f-inj, f-lar, f-rs, f-split, f-unk
└── docs/
    ├── spec/                     especificación (24 archivos, fuente de verdad)
    ├── plan-de-implementacion.md plan paso a paso H2–H10 (1283 líneas)
    ├── estado-del-proyecto.md    estado por módulo e historia
    ├── vision.md                 objetivos posteriores al MVP
    ├── resumen-completo.md       este archivo
    ├── codigo-completo.md        volcado de todos los archivos versionados
    └── bitacora/                 README (estado por hito), bloqueos.md, un .md por módulo, pruebas/<HU>.json, h0-p1.md
```

Todavía **no existe** `ee/` (código de la versión empresarial, ADR-002; no es del MVP).

Tamaño aproximado: ~38 400 líneas de Go de producción y 196 archivos de prueba.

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
- **Orquestador (`pipeline`):** etapas con artefactos, manifiestos, orden, reanudación y `run.json`. Defecto conocido: si
  `execution` se reutiliza al reanudar, el sistema no está corriendo y `explore` falla.
- **Pasarela LLM (`llm`):** adaptadores Anthropic y compatible OpenAI, salida validada contra esquema, presupuesto por etapa
  (`ErrBudgetExceeded` → código de salida 3), errores del proveedor, proveedor simulado `llmtest`. `llm.model` (potente) y
  `llm.fast_model` (barato, D-03).
- **Telemetría (`telemetry`):** logs sin secretos, registro y consulta de consumo, alertas. Falta el almacén SQLite del servidor.

### CLI, ingesta, configuración (H1–H2)
- Comandos `generate`, `status`, `cost`, `adapters`; códigos de salida; idioma es/en de los mensajes.
- Repo remoto y proyecto local, `config.yml` con esquema, copia aislada con `git archive`, submódulos y LFS, identidad,
  limpieza y límites.
- **Falta:** HU-CLI-01 completa (validar key y modelo antes de las etapas; cablear reparador, extractor LLM, datos sintéticos,
  aislamiento y barrido en `generate`), y los comandos `init`, `review`, `package`.

### Análisis (H4)
- Detección de stack, OpenAPI, tree-sitter con adaptadores para Laravel, Spring y React, extractor LLM, reglas extensibles
  (`bunji adapters`, carpeta del usuario).
- **Falta:** HU-ANA-02 (introspección del sistema en ejecución, va en H6) y la extracción de rutas de F-UNK (BL-004: Ruby).

### Ejecución (H5)
- Cascada compose → Railpack → agente de reparación → flujo asistido con preguntas tipadas; receta reproducible con hash de
  lockfiles; entorno y salud (APP_KEY Laravel, salud sin 5xx); procesos en segundo plano con planificador y reloj inyectado;
  gateway Caddy de mismo origen.
- **Aislamiento (EJE-09):** red `sandbox` con `internal: true`, solo el gateway publica puerto en `127.0.0.1`, límites por
  contenedor (1024 MB, 2 CPU, 512 procesos por defecto), etiquetas `bunji.run` y `Sweep` de ejecuciones huérfanas.
- Docker se usa por CLI (`docker compose`, `docker buildx`), no con el cliente Go.

### Datos ficticios (H5)
- Esquema real (migración tipada, `schema.json`), seeders y factories, usuarios por rol.
- **Sintéticos (`seed/synth`):** rellena solo las tablas que los seeders dejaron vacías, con semilla fija por proyecto; valida
  llaves foráneas, únicos y checks, rompe ciclos; el LLM solo mapea columnas no reconocidas (`column-mapping.json`).
- **`dbclone`:** PostgreSQL (template DB), MySQL (dump/restore), SQLite (copia de archivo); lo usará la réplica en H8.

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
- **ANA-02:** introspección de las rutas del framework en ejecución.
- Pendientes menores: controles sueltos sin `<form>` no se sondean; un mensaje sin campo no se registra.

### Revisión y empaquetado (H7)
- **`internal/review` (REV-01..05):** decisiones del dev en `review.yml`, pendientes, **modelo publicado** (sin pantallas
  ocultas ni código fuente), comando `bunji review`, esquema `schemas/review.schema.json`.
- **`internal/pack` + `internal/manifest` (EMP-01..05):** paquete versionado, manifiesto, compose de despliegue, imagen de la
  réplica, comandos `bunji package` y `bunji deploy`. Imágenes solo por `.tar`, sin registro.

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

---

## 6. Fixtures

| Fixture | Estado | Uso |
| --- | --- | --- |
| f-demo | existe | demo del MVP (D-13) |
| f-cmp | existe | proyecto con compose propio |
| f-inc | existe | proyecto incompleto: flujo asistido |
| f-inj | existe | contenido con inyecciones (EXP-09, AGE-08) |
| f-lar | existe | Laravel (esqueleto v13.11.0 + app; `model.json` hecho a mano, D-04) |
| f-rs | existe | Vite React + Spring Boot |
| f-split | existe | frontend y backend separados |
| f-unk | existe | Sinatra (Ruby), stack desconocido |
| F-OAU | existe (`f-oau/configurable`, `f-oau/fixed`) | login OAuth en sus dos variantes (A de SIM-02, REP-09); sus A necesitan Docker y Railpack |
| F-2FA | existe | correo, SMS (Twilio) y TOTP (A de SIM-04); sus A necesitan Docker y Railpack |
| F-EXT | existe | pago (Stripe), mapa (Google Maps) y un host sin simulador (SIM-05, REP-07.2); sus A necesitan Docker y Railpack |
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

---

## 8. Bloqueos y problemas abiertos

| ID | Descripción | Salida sugerida |
| --- | --- | --- |
| BL-001 | En la nube, Composer no descarga de GitHub (403); F-LAR no construye | correr en máquina con red normal |
| BL-002 | En la nube, Maven/Java no confía en el proxy TLS; F-RS no construye | igual |
| BL-003 | `bunji-replica` no puede usar el paquete raíz `i18n/` (textos duplicados en `internal/replica/locales`) | el dueño decide: ampliar D-01, mover el embed a `internal/i18n`, o mantener |
| BL-004 | F-UNK es Ruby y falta `tree-sitter-ruby` (dependencia fuera del stack) | autorizar la dependencia, crear otro fixture, o dejar T-ANA-06.1 parcial |
| BL-005 | La sesión no construye con Railpack: el proxy bloquea `pkg-containers.githubusercontent.com` y `mise.jdx.dev` | permitir esos hosts o correr I/A en máquina con red normal |
| BL-006 | Pruebas E y H10 necesitan la API key del dueño | exportar la key y correr `go test -tags eval ./...` y H10 |
| BL-007 | Los recursos de CDN fallan en el sandbox y la revisión oculta casi toda la app | **resuelto por D-17**: los hosts externos se registran aparte |
| BL-008 | Django con `ALLOWED_HOSTS` fijo responde 400 al navegador de la exploración | **resuelto por D-18**: el navegador entra por el gateway como proxy |
| RP-09 | Umbrales de fidelidad, cobertura, costo y tiempo | medir en H10 |
| RP-15…21 | Hallazgos de P1 | diseñar en sus historias |
| RP-22 | Laravel y Spring sin validar de verdad | validar en H10 |
| RP-23 | Railpack exige el almacén de imágenes de containerd | detectarlo y explicarlo |

---

## 9. Lista de lo que falta

### A. Correr pruebas que ya están escritas (necesitan Docker y red normal)
1. **I/A de H5:** corridas con Docker real el 2026-12-17 (el demonio sí arranca en la sesión): **pasan** DAT-05 (PostgreSQL y
   MySQL), la restauración de EXP-04, DAT-03 con PostgreSQL y SIM-03 con Mailpit. **Siguen sin correr** las de EJE-09
   (aislamiento real: conexión directa bloqueada, tope de memoria, barrido) porque construyen con Railpack (BL-005).
2. **I/A que levantan fixtures con Railpack** (F-DEMO, F-CMP, F-INC): EJE, DAT, EXP (T-EXP-02.1, 02.2, 02.4 y las de sondeo,
   LLM acotado, destructivas y límites), ANA-02 (BL-005).
3. **Las de F-LAR y F-RS** (BL-001/BL-002): EJE-02, 05, 06, 07; DAT-02, 04; REG-01..04; REV-02.2/02.3; EMP-02, 03, 05; MOD-05.2.
4. **I/A de sesiones y despliegue:** REP-01..06 con navegador, REP-09, REP-11.3/11.4, EMP-02..05, REV-01.2/01.3/03/04.
5. **Pruebas E** (LLM real): T-AGE-04.3, 06.1, 08.1–08.3 (BL-006).
6. **Diferidas por D-04** (9): T-ORQ-01.1, 01.2, 02.1, 03.1, 03.2; T-OBS-01.1; T-CLI-04.1; T-CLI-05.2; T-REP-07.2.
   Se ejecutan al cerrar su hito dependiente.
7. **Prueba extra de cierre de H6:** comparar `testdata/fixtures/f-lar/model.json` (hecho a mano) con el modelo producido por la
   exploración real y registrar las diferencias.

### B. Código que falta
1. ~~**Cableado de `bunji generate`**~~ **Hecho (2026-12-17):** `cmd/bunji/wire.go` arma por corrida la pasarela LLM (solo si hay
   proveedor), el agente de reparación, el aislamiento con límites, los datos sintéticos y `Sweep`. Pendiente de validar de
   punta a punta con una app real (BL-005): la red del navegador pasó a `<proyecto>_sandbox` en un sandbox aislado.
2. ~~**Etapa `simulators` y contenedor del proxy**~~ **Hecho (2026-12-17):** `cmd/bunji-sim` (tercer ejecutable), imagen
   `bunji-sim:<versión>` construida con `EnsureSimulatorsImage`, etapa `simulators` antes de `execution` y CA montada en cada
   componente. La I con Docker real pasa. La cascada ya declara `oidc` y `s3` (se leen del `.env.example`) y su I con Docker real pasa.
   **Falta** una corrida con una app real (los fixtures F-OAU, F-2FA y F-EXT ya existen). Detalle en `docs/bitacora/simulators.md`.
3. **Comando `bunji init`** (único stub que queda): la spec no define su comportamiento y implementarlo exige cambiar `TestNotImplementedCommands`; espera decisión del dueño.
4. ~~**`schemas/generate.schema.json`**~~ **Hecho (2026-12-17)**, con prueba de las cinco formas de salida.
5. **Emisor de tokens del login simulado:** el `iss` es `http://<host>/default`; una app que lo valide contra
   `https://accounts.google.com` lo rechaza (HU-SIM-02, límite documentado).
6. **Proyectos con compose propio:** solo reciben etiquetas y límites; su red no se cierra.
7. **HU-SIM-02 T-SIM-02.3** (pendiente) y **T-SIM-03.1** (parcial).
8. **Imágenes por registro** (hoy solo `.tar`) en `pack`; `bunji review` no comprueba que la corrida sea del repositorio indicado.
9. **Exploración:** sondear controles sueltos sin `<form>` y registrar mensajes sin campo.
10. **Extracción de rutas de Ruby** (BL-004: gramática fuera del stack).

### C. Fixtures que faltan
ninguno: F-NOS, F-SUB y F-PRV no son carpetas, las construyen sus pruebas (esquema en `internal/seed/synth`, repos git temporales con `ingesttest.NewGitServer`).

### D. Decisiones del dueño
- **BL-003:** ¿ampliar D-01, mover el `go:embed` de `i18n` a `internal/i18n`, o mantener los textos duplicados?
- **BL-004:** ¿autorizar `tree-sitter-ruby`, crear otro fixture o dejar T-ANA-06.1 parcial?
- **BL-010:** ¿que T-EJE-02.3 espere `gateway`, como T-EJE-08.1?
- **API key del LLM** (BL-006) y elegir el proyecto open source en Python o Node para H10.
- Renombrar el repositorio remoto `camtordev/camtidev` a `bunji` en GitHub.
- Permitir en la red de la sesión `pkg-containers.githubusercontent.com` y `mise.jdx.dev` (BL-005), si se quiere correr I/A aquí.

### E. H10 — validación con proyectos reales
- Prueba de punta a punta sobre **F-LAR** y **F-RS**.
- Los tres proyectos reales del dev más uno open source.
- Mediciones que fijan los umbrales de RP-09; validar Laravel y Spring (RP-22).
- Cerrar todas las pruebas diferidas de D-04.

### F. Documentación atrasada
- `docs/estado-del-proyecto.md` (fecha 2026-11-01) y la sección A.1 de `docs/plan-de-implementacion.md` siguen describiendo un
  proyecto con 42 de 96 historias; hay que actualizarlos con este estado.
- El defecto de reanudación (execution reutilizada sin sistema corriendo) quedó resuelto por `pipeline.Standalone` (REG-01);
  confirmar con la A de F-LAR.

### G. Posterior al MVP (`docs/vision.md`)
HU-EMP-06 (servicio hospedado), HU-LLM-06 (caché de prompts), mapa del sistema como formato estándar y servidor MCP, pruebas
generadas y regresión, LLM propio y pequeño, formato portable `.camti`, reportes con datos reales, chatbot en producción, `ee/`.

---

## 10. Orden recomendado para terminar

1. Cablear `generate` en `main` (LLM, reparador, aislamiento, sintéticos, barrido) y la etapa/contenedor de simuladores; `init`.
2. En una máquina con Docker y red normal: correr todas las I/A (lista A.1–A.4) y arreglar lo que salga.
3. Escribir y correr las pruebas A de F-OAU, F-2FA y F-EXT (F-NOS, F-SUB y F-PRV ya los arman sus pruebas).
4. Con la API key: pruebas E y H10 (A.5, A.7, E).
5. Actualizar `estado-del-proyecto.md` y `plan-de-implementacion.md`; cerrar bitácora de H10.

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

Estado de la suite al cierre de H9 en código: `go test ./...` sin fallos (y `-race` en `internal/replica`), `golangci-lint` con y sin el tag `integration` sin incidencias,
`gofmt -l .` vacío, `internal/archtest` en verde.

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
| Estado por módulo e historia | `docs/estado-del-proyecto.md` (desactualizado: ver sección 9.F) |
| Decisiones D-01…D-16 y estado por hito | `docs/bitacora/README.md` |
| Bloqueos | `docs/bitacora/bloqueos.md` |
| Detalle por módulo | `docs/bitacora/{llm,telemetry,pipeline,cli,archtest,config,ingest,execution,seed,dbclone,simulators,explore,model,replica,agent,widget,analysis,review,pack,regen}.md` |
| Resultado por prueba | `docs/bitacora/pruebas/<HU>.json` |
| P1 | `docs/bitacora/h0-p1.md` |
| Visión posterior al MVP | `docs/vision.md` |
