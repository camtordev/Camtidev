# Bunji — resumen completo del proyecto

Fecha de corte: 2026-12-17. Rama de trabajo: `claude/beautiful-wozniak-5stryr` (65 commits, árbol limpio al último chequeo).
Este documento junta en un solo lugar qué es Bunji, cómo está organizado el repositorio, qué está hecho, qué falta y qué se
planificó. No sustituye a la especificación (`docs/spec/`, fuente de verdad) ni al plan detallado
(`docs/plan-de-implementacion.md`); los resume y los pone al día hasta el cierre de H5.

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
- **CI suspendido (D-15):** la suite se corre en local; lo que la nube no puede construir (BL-001, BL-002) se corre en una
  máquina con red normal.

### Tabla de hitos

| Hito | Contenido | Historias | Estado hoy |
| --- | --- | --- | --- |
| H0 | Prototipo P1 | — | **Cerrado** (D-13): peliculas y realworld 2/2 |
| H1 | Fundaciones y transversales | ORQ-01..04, LLM-01..05, OBS-01..03, CLI-05, CLI-06 | **Hecho** (falta almacén SQLite de OBS-01) |
| H2 | Entrada del proyecto | CLI-01..04, ING-01..04 | **Casi**: falta CLI-01 completa |
| H3 | Modelo del sistema | MOD-01..05 | **Hecho** |
| H4 | Análisis estático | ANA-01, 03..06 | **Casi**: T-ANA-06.1 parcial (BL-004) |
| H5 | Ejecución, datos, simuladores | EJE-01..09, DAT-01..05, SIM-01..05 | **Código completo**; pruebas con Docker sin correr |
| H6 | Análisis en ejecución y exploración | ANA-02, EXP-01..09 | **Parcial**: EXP-01, 05, 06, 09 hechas |
| H7 | Revisión y empaquetado | REV-01..05, EMP-01..05 | **Pendiente** |
| H8 | Réplica y agente | REP-01..11, AGE-01..10 | **Parcial**: REP-07, 08, 10; AGE-01, 03, 04, 08, 10 |
| H9 | Regeneración | REG-01..04 | **Pendiente** |
| H10 | Validación con proyectos reales | — | **Pendiente** (necesita la API key) |

Posteriores al MVP: HU-EMP-06 (servicio hospedado), HU-LLM-06 (caché de prompts).

### Avance en cifras

Historias MVP: 96. Completadas: **62** (~65 %). Parciales: HU-CLI-01 (solo CA-01.7) y HU-ANA-06 (rutas de F-UNK).
El número anterior del documento de estado (42 de 96, ~44 %) quedó viejo tras H4 y H5.

| Módulo | Hechas / total | Pendientes |
| --- | --- | --- |
| ORQ (orquestador) | 4/4 | — |
| LLM (pasarela) | 5/5 | LLM-06 es posterior al MVP |
| OBS (observabilidad) | 3/3 | almacén SQLite del servidor |
| CLI | 5/6 | CLI-01 (validar key/modelo, cablear todo) |
| ING (ingesta) | 4/4 | — |
| MOD (modelo) | 5/5 | modelo publicado (lo produce `review`) |
| ANA (análisis) | 5/6 | ANA-02 (H6); ANA-06 parcial |
| EJE (ejecución) | 9/9 | falta contenedor de simuladores; I con Docker |
| DAT (datos) | 5/5 | I con Docker |
| SIM (simuladores) | 5/5 | etapa `simulators`, fixtures, I/A |
| EXP (exploración) | 4/9 | EXP-02, 03, 04, 07, 08 |
| REV (revisión) | 0/5 | todas |
| EMP (empaquetado) | 0/5 | todas |
| REP (réplica) | 3/11 | REP-01..06, 09, 11 |
| AGE (agente) | 5/10 | AGE-02, 05, 06, 07, 09 |
| REG (regeneración) | 0/4 | todas |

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
│   ├── bunji/                    CLI (Cobra): generate, status, cost, adapters; init/review/package son stubs
│   └── bunji-replica/            servidor: serve, token create|list|revoke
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
│   │   └── exploretest/              sitio falso para pruebas U
│   ├── model/ (+modeltest)       modelo del sistema: hechos con evidencia, reconciliación, consultas, JSON canónico
│   ├── replica/ (+assets, locales)   proxy inverso, inyección del widget, tokens SQLite, SSE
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
├── testdata/fixtures/            f-demo, f-cmp, f-inc, f-lar, f-rs, f-split, f-unk
└── docs/
    ├── spec/                     especificación (24 archivos, fuente de verdad)
    ├── plan-de-implementacion.md plan paso a paso H2–H10 (1283 líneas)
    ├── estado-del-proyecto.md    estado por módulo e historia
    ├── vision.md                 objetivos posteriores al MVP
    ├── resumen-completo.md       este archivo
    └── bitacora/                 README (estado por hito), bloqueos.md, un .md por módulo, pruebas/<HU>.json, h0-p1.md
```

Todavía **no existen**: `internal/review`, `internal/pack`, `internal/regen`, `internal/manifest`, `ee/`.

Tamaño aproximado: ~27 600 líneas de Go de producción y 142 archivos de prueba.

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

### Exploración (H6, parcial)
- Recorrido por rol, fallos técnicos, evidencia (capturas, hash en `evidence-index.json`), contenido de la app tratado como
  dato. Driver chromedp con `chromedp/headless-shell` por digest.
- La interfaz `Tab` hoy tiene `Visit`, `Submit`, `Close`; no tiene `Click`.

### Modelo del sistema (H3)
- Esquema versionado, hechos con evidencia, reconciliación, consultas para el agente, JSON canónico determinista.
- **Falta:** el *modelo publicado* (sin pantallas ocultas ni código fuente), que produce `review`. Hoy la réplica sirve el
  modelo completo (riesgo AM-06).

### Réplica, agente y widget (H8, parcial)
- Proxy inverso con inyección del widget (también WebSocket), tokens en SQLite con revocación, límite de tasa y autenticación
  básica opcional, indicadores de simulación.
- Agente: guía con resaltado, explica desde el modelo, veracidad (descarta afirmaciones sin referencia y se abstiene),
  resistencia a inyecciones, salida segura (markdown-it con `html:false`, DOMPurify, CSP).
- **Limitación del MVP actual:** una sola sesión compartida; todos los visitantes comparten datos.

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
| f-inc | existe | proyecto incompleto: preguntas del flujo asistido |
| f-lar | existe | Laravel (esqueleto v13.11.0 + app; `model.json` hecho a mano, D-04) |
| f-rs | existe | Vite React + Spring Boot |
| f-split | existe | frontend y backend separados |
| f-unk | existe | Sinatra (Ruby), stack desconocido |
| F-OAU | **falta** | login OAuth (pruebas A de SIM-02) |
| F-2FA | **falta** | segundo factor (pruebas A de SIM-04) |
| F-EXT | **falta** | integraciones externas (SIM-05, REP-07.2) |
| F-NOS | **falta** | proyecto sin simulador |
| F-SUB | **falta** | submódulos |
| F-PRV | **falta** | proyecto privado |
| F-INJ | **falta** | inyecciones en el contenido (EXP-09, AGE-08) |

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
| RP-09 | Umbrales de fidelidad, cobertura, costo y tiempo | medir en H10 |
| RP-15…21 | Hallazgos de P1 (servicios no declarados, salud con falsos positivos, datos no SQL, versiones sin fijar…) | diseñar en sus historias |
| RP-22 | Laravel y Spring sin validar de verdad | validar en H10 |
| RP-23 | Railpack exige el almacén de imágenes de containerd | detectarlo y explicarlo |

Otros pendientes técnicos:

1. **Defecto de reanudación** (`execution` reutilizada sin sistema corriendo; `internal/pipeline`, HU-ORQ-03).
2. **Una sola sesión compartida** en la réplica (decisión del MVP, se resuelve con REP-01..06).
3. **Sin modelo publicado** (se resuelve con REV).
4. **Falta `schemas/generate.schema.json`** para `generate --json`.
5. **Proxy de simuladores fuera de la red interna:** hoy corre dentro del proceso del dev; con la red `internal: true` los
   contenedores no lo alcanzan. Falta una imagen que lo corra dentro de la red y la etapa `simulators` antes de `execution`.
6. **Emisor de tokens del login:** el `iss` es `http://<host>/default`; una app que lo valide contra `https://accounts.google.com`
   lo rechaza.
7. **Proyectos con compose propio:** solo reciben etiquetas y límites; su red no se cierra.
8. **Marcar integraciones no disponibles** en el modelo (`int_`, `disponible: false`), parte de H7.
9. **Repositorio remoto** sigue llamándose `camtordev/camtidev`; el dueño debe renombrarlo a `bunji`.
10. **Documentación vieja:** `docs/estado-del-proyecto.md` tiene fecha 2026-11-01 y secciones 4.4–4.7 y la lista de "no existen
    todavía" desactualizadas; este archivo es la versión al día.

---

## 9. Qué falta, hito por hito

### Pendiente de H5 (solo ejecución, no escritura)
- Correr las pruebas I/A con Docker de SIM-03, DAT-03, DAT-05 y EJE-09 (escritas, no ejecutadas: el demonio no arranca en la nube).
- Crear los fixtures F-OAU, F-2FA, F-EXT y las pruebas A de SIM-02, SIM-04 y las de punta a punta de SIM-05.
- Contenedor del proxy de simuladores dentro de la red interna y etapa `simulators` (llega con HU-CLI-01 y el cableado de EJE-09).

### H6 — Exploración (plan en `docs/plan-de-implementacion.md`, Parte F, líneas 726–838)
- **HU-EXP-02 Estados:** huella de pantalla con AX-tree filtrado, granularidad fina y gruesa, archivo de frontera; requiere
  extender `Tab` con acciones (`Click`) y `Element.Popup`.
- **HU-EXP-03 Sondeo de validaciones:** probar valores inválidos y capturar los mensajes reales de error (hoy no se capturan).
- **HU-EXP-04 Destructivas y reproducible:** detectar acciones destructivas, restaurar con `dbclone`, exploración repetible.
- **HU-EXP-07 Uso acotado del LLM:** llenado de formularios con LLM bajo presupuesto.
- **HU-EXP-08 Límites:** topes de estados, tiempo y costo (hoy hay un tope simple).
- **HU-ANA-02 Introspección** del sistema en ejecución (rutas y OpenAPI en vivo).
- Cierre de H6: F.6 (rutas inaccesibles, F-INJ) y F.7 (cerrar las pruebas diferidas de D-04, incluida la comparación del modelo
  de F-LAR hecho a mano con el producido por exploración real).

### H7 — Revisión y empaquetado
- **HU-REV-01..05** (`internal/review`): revisión del modelo por el dev, `review.yml`, ocultar pantallas, `Applier.Apply` que
  produce el **modelo publicado**; `review` hoy es stub. T-REV-02.2/02.3 diferidas a H9.
- **HU-EMP-01..05:** `internal/manifest` (compartido, D-01), paquete (`internal/pack`), despliegue en el servidor del cliente;
  `package` hoy es stub. HU-EMP-06 (hospedado) es posterior al MVP.

### H8 — Réplica y agente (resto)
- **HU-REP-01..06:** sesión por enlace con base clonada (`dbclone`), aislamiento, reinicio, rol, máximo de sesiones,
  expiración por inactividad.
- **HU-REP-09:** OAuth en la réplica. **HU-REP-11:** Docker restringido (socket-proxy, runc endurecido, gVisor).
- **HU-AGE-02** verificación de la guía; **05** visibilidad (depende de revisión); **06** idioma (E + paridad es/en);
  **07** límites de uso; **09** conversación por sesión.
- BL-003 (textos es/en de la réplica).

### H9 — Regeneración
- **HU-REG-01..04** (`internal/regen`): detectar cambios del repo, regenerar de forma incremental, conservar la revisión del dev
  y reportar diferencias. Cierra T-REV-02.2/02.3.

### H10 — Validación con proyectos reales
- Prueba final de punta a punta sobre **F-LAR** y **F-RS** (en máquina con red normal por BL-001/BL-002).
- Los tres proyectos reales del dev más uno open source (Python o Node, a elegir antes del hito).
- Pruebas E con LLM real (`BUNJI_LLM_KEY`): T-AGE-04.3, 06.1, 08.1–08.3.
- Mediciones que fijan los umbrales de RP-09; validar Laravel y Spring (RP-22).

### Transversal / CLI
- HU-CLI-01 completa; defecto de reanudación; HU-OBS-01 almacén SQLite; `schemas/generate.schema.json`; `init`, `review`,
  `package`; inglés del contenido generado (hoy solo español).

---

## 10. Orden recomendado para continuar

1. **H6** completo (EXP-02, 03, 04, 07, 08, ANA-02, F.6/F.7). Es lo que sigue en el plan.
2. **HU-CLI-01** y cableado de `generate` (validar key/modelo; reparador, extractor LLM, sintéticos, aislamiento, barrido).
3. **H7** (revisión y empaquetado) → **H8** (sesiones, OAuth, Docker restringido, agente restante) → **H9**.
4. En una máquina con Docker y red normal: correr todas las I/A escritas, BL-001/BL-002, y crear los fixtures que faltan.
5. **H10** con la API key (el dueño aún no la tiene; las pruebas E y H10 quedan diferidas hasta entonces).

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

Estado de la suite al cierre de H5: `go test ./...` sin fallos, `golangci-lint` con y sin el tag `integration` sin incidencias,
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
| Estado por módulo e historia | `docs/estado-del-proyecto.md` (parcialmente desactualizado; ver sección 8) |
| Decisiones D-01…D-16 y estado por hito | `docs/bitacora/README.md` |
| Bloqueos | `docs/bitacora/bloqueos.md` |
| Detalle por módulo | `docs/bitacora/{llm,telemetry,pipeline,cli,archtest,config,ingest,execution,seed,dbclone,simulators,explore,model,replica,agent,widget,analysis}.md` |
| Resultado por prueba | `docs/bitacora/pruebas/<HU>.json` |
| P1 | `docs/bitacora/h0-p1.md` |
| Visión posterior al MVP | `docs/vision.md` |
