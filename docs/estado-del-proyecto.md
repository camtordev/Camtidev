# Estado del proyecto Bunji y guía para continuar

> **Aviso (2026-12-17):** las secciones 4 a 9 de este archivo describen el estado del 2026-11-01 y están **desactualizadas**.
> El estado vigente, la estructura del repositorio y la lista de lo que falta están en `docs/resumen-completo.md`
> (H0 a H9 completos en código, 96 de 96 historias). Aquí solo se corrigieron el avance, la sección 4.7 y la cabecera.

Fecha de corte original: 2026-11-01. Rama: `claude/beautiful-wozniak-5stryr`. Este documento es el punto de entrada
para quien continúe el trabajo (persona o IA). La especificación (`docs/spec/`) sigue siendo la fuente de
verdad; este archivo resume qué se hizo, cómo, qué falló y qué falta, con referencias a la especificación.

## 0. Cómo usar este documento

1. Lee `CLAUDE.md` (reglas no negociables, comandos, bitácora).
2. Lee la sección 3 (decisiones D-01 a D-13): cambian partes de la especificación original.
3. Mira la sección 4 (estado por módulo) para saber qué historia tocar.
4. Antes de trabajar, prepara el entorno (sección 6) y corre la suite (sección 9).
5. Sigue el orden de la sección 8.

Leyenda de pruebas: **✅** pasa · **☁** escrita según la spec, solo se puede ejecutar en CI (BL-001/BL-002) ·
**⏸** diferida por D-04 · **✍** escrita, sin ejecutar (prueba E, falta la API key) · **❌** pendiente (no existe) ·
**◐** pasa con una adaptación documentada.

## 1. Resumen

- **Qué es:** CLI `bunji` (máquina del dev) que analiza un repo web, lo levanta en contenedores, lo explora
  con un navegador y produce un modelo del sistema; y servidor `bunji-replica` que sirve una réplica
  navegable con un agente que guía al cliente final (`docs/spec/01-contexto-y-alcance.md`).
- **Alcance vigente (D-14):** el MVP es el plan completo H1–H10; el MVP reducido de D-09 fue revocado.
- **Avance aproximado del MVP completo:** todas las historias de H1 a H9 están en código (96 de 96); lo que falta son pruebas
  I/A que necesitan Docker con red normal, la prueba E y H10 (necesita la API key). Ver `docs/resumen-completo.md`.
- **Recorrido que ya funciona de punta a punta (local):** `bunji generate --path testdata/fixtures/f-demo`
  → ingesta → ejecución (Railpack) → seed → exploración (chromedp) → modelo guardado → `bunji-replica serve`
  con token → banner + widget → agente responde "¿cómo creo un cliente?" con pasos y resaltado real
  (prueba A `TestReplicaFDemo`).
- **Bloqueante principal ahora:** CI rojo en los jobs I y A (sección 7.1).

## 2. Estructura del código (lo que existe)

```
cmd/bunji/              CLI (Cobra)
cmd/bunji-replica/      servidor de réplica (serve, token create|list|revoke)
internal/archtest/         reglas de dependencia y límite de 500 líneas (.ts/.tsx/.yaml)
internal/cli/              comandos, códigos de salida, cableado de generate/status/cost, etapa de modelo
internal/config/           .bunji/config.yml (YAML con nodos, esquema, advertencias de secretos)
internal/ingest/           copia aislada (git archive / ls-files), clave de análisis
internal/execution/        cascade/, recipe/, sandbox/, executiontest/ (ajuste de red solo para pruebas)
internal/seed/             seeders del proyecto y usuarios por rol
internal/explore/          exploración; chrome/ (driver chromedp)
internal/model/            modelo del sistema (entidades, hechos, consultas, JSON canónico)
internal/replica/          proxy inverso, inyección, tokens SQLite, SSE, locales/ (BL-003), assets/ (bundle)
internal/agent/            agente explicador (herramientas = consultas del modelo)
internal/llm/              pasarela LLM (Anthropic, compatible con OpenAI), llmtest/ (proveedor simulado)
internal/pipeline/         orquestador, artefactos, manifiestos, reanudación, run.json
internal/telemetry/        logs con enmascarado, consumo, costo, alertas
internal/i18n/  i18n/      cargador y traducciones es/en de la CLI
web/widget/                widget Preact (go generate con esbuild); bundle en internal/replica/assets
schemas/                   config, recipe, status, cost, replica, model/
testdata/fixtures/         f-demo, f-cmp, f-inc, f-lar (+ model.json hecho a mano), f-rs
docs/spec/                 especificación (fuente de verdad)
docs/bitacora/             bitácora por módulo, pruebas/*.json, bloqueos.md, h0-p1.md, p1/
```

No existen todavía: `internal/{analysis,simulators,review,pack,regen,dbclone,manifest}`, `adapters/`,
`simulators/` (catálogo), `ee/`.

Dependencias fijadas (todas del stack, `docs/spec/03-stack-tecnologico.md`): cobra v1.10.2, yaml v3.0.6,
testify v1.12.1, jsonschema/v6 v6.0.3, anthropic-sdk-go v1.82.0, openai-go/v3 v3.81.0, chromedp v0.21.0,
cdproto v0.157.8, modernc.org/sqlite v1.60.1, golang.org/x/time v0.16.0, esbuild v0.28.2. Go 1.26 (go.mod).
Railpack CLI 0.43.0 (sha256 del tar en `.github/workflows/ci.yml`). npm del widget: preact 10.29.8,
driver.js 1.10.1, markdown-it 15.0.3, dompurify 3.4.17.

## 3. Decisiones aprobadas por el dueño (cambian la spec)

Registro completo con archivos tocados: `docs/bitacora/README.md` → "Cambios de especificación aprobados".

| ID | Resumen | Dónde |
| --- | --- | --- |
| D-01 | Paquetes compartidos `dbclone`, `manifest`, `i18n`; `cmd/bunji-replica` solo depende de replica, agent, model, llm, telemetry, config, dbclone, manifest, i18n | `04`, `11`, `15`, `20`, `21` |
| D-02 | Stack: `golang.org/x/time/rate`, `esbuild` | `03` |
| D-03 | `llm.model` (potente) y `llm.fast_model` (barato, cae a model); CA/T-CLI-01.7 | `11`, `24` |
| D-04 | Modelo de F-LAR hecho a mano; regla de pruebas diferidas | `10`, `18`, `11`, `19` |
| D-05 | Planificador: Bunji invoca `schedule:run` en cada tick del reloj controlable | `14`, `10` |
| D-06 | Hash de capturas en `evidence-index.json`, fuera del grafo canónico | `17`, `18` |
| D-07 | `.golangci.yml`; sección `05-reglas-de-codigo.md`; P1 en `spikes/` | `05`, `08` |
| D-08 | H1–H4 en paralelo con P1; ejecución espera a P1 | `08`, `09` |
| D-09 | **MVP reducido** (recorrido de 4 pasos), sin agentes en paralelo, estilo caveman en chat | `09` |
| D-10 | Historias del MVP completas con todas sus pruebas; P1 con repos públicos | `08`, `09` |
| D-11 | P1 provisional con 2 proyectos habilita la ejecución | `08` |
| D-12 | HU-REP-10 (token) entra al MVP | `09` |
| D-13 | P1 cerrado con 2 de 2; demo = `testdata/fixtures/f-demo` | `08`, `09` |

El MVP reducido está definido en `docs/spec/09-plan-de-entrega.md` → "MVP reducido (D-09)".

## 4. Estado por módulo, historia y prueba

### 4.0 H0 — Prototipo P1 (`docs/spec/08-fase-0-…`) — **cerrado (D-13)**

| Proyecto | Commit | Resultado |
| --- | --- | --- |
| peliculas (Express+TS+Fuseki) | `06b8acd` | ✅ Railpack, 2 preguntas, 0 tokens, reproducible (respuestas propuestas por el agente; el dueño dejó avanzar) |
| realworld (React SPA incompleta) | `ee72eba` | ✅ Railpack, 2 preguntas (la 2.ª por fallo de arranque → `RAILPACK_SPA_OUTPUT_DIR`), reproducible |
| pingcrm (Laravel+Vue) | `59c77d0` | ❌ no construye en la nube (BL-001); no se corrió en otra máquina |
| petclinic-reactjs (React+Spring) | `4a6c26d` | ❌ no construye en la nube (BL-002) |

Evidencia: `docs/bitacora/h0-p1.md`, `docs/bitacora/p1/`. Hallazgos → RP-15 a RP-22. `spikes/` fue borrado
(está en el historial de git, commit `2db107a` y anteriores).

### 4.1 Transversales (`docs/spec/24-modulos-transversales.md`) — H1

| HU | Estado | Pruebas | Código |
| --- | --- | --- | --- |
| HU-ORQ-01 Progreso y estado | Hecha | ⏸ T-ORQ-01.1, ⏸ 01.2 (necesitan generación de F-LAR/F-INC); lógica cubierta con pruebas extra | `internal/pipeline` |
| HU-ORQ-02 Artefactos y orden | Hecha | ⏸ 02.1, ✅ 02.2 | `internal/pipeline` |
| HU-ORQ-03 Reanudación | Hecha, **con defecto** (7.2) | ⏸ 03.1, ⏸ 03.2 | `internal/pipeline` |
| HU-ORQ-04 Logs sin secretos | Hecha | ✅ 04.1, ✅ 04.2 | `internal/telemetry` |
| HU-LLM-01 Proveedores | Hecha | ✅ 01.1, ✅ 01.2 (I) | `internal/llm` |
| HU-LLM-02 Salida validada | Hecha | ✅ 02.1, ✅ 02.2 | `internal/llm` |
| HU-LLM-03 Presupuesto | Hecha | ✅ 03.1 (I; código 3 mapeado en `internal/cli`), ✅ 03.2 | `internal/llm`, `internal/cli` |
| HU-LLM-04 Errores del proveedor | Hecha | ✅ 04.1–04.3 | `internal/llm` |
| HU-LLM-05 Proveedor simulado | Hecha | ✅ 05.1–05.3 | `internal/llm/llmtest` |
| HU-LLM-06 Caché de prompts | Posterior al MVP (spec) | — | — |
| HU-OBS-01 Registro de consumo | Hecha (JSONL); **falta** el almacén SQLite del servidor | ⏸ 01.1, ⏸ 01.2, ✅ 01.3 | `internal/telemetry` |
| HU-OBS-02 Consulta de consumo | Hecha | ✅ 02.1, ✅ 02.2 | `internal/telemetry`, `internal/cli` |
| HU-OBS-03 Alertas | Hecha | ✅ 03.1 | `internal/telemetry` |

Reglas de código (`docs/spec/05-reglas-de-codigo.md`): ✅ T-COD-01.1 (golangci-lint en CI), ✅ 01.2, ✅ 01.3
(`internal/archtest`).

### 4.2 CLI y configuración (`docs/spec/11-modulo-cli-y-configuracion.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-CLI-01 Configurar el LLM | **Parcial**: solo CA-01.7 (fast_model). `llm.Client.Validate` existe pero la CLI no valida key/modelo antes de iniciar etapas | ✅ T-CLI-01.7; ❌ 01.1–01.6 |
| HU-CLI-02 Repo remoto | Hecha | ✅ 02.1–02.5 |
| HU-CLI-03 Proyecto local | Hecha | ✅ 03.1–03.4 |
| HU-CLI-04 config.yml | Hecha | ⏸ 04.1 (plan de exploración), ✅ 04.2–04.4 |
| HU-CLI-05 Comandos y salida | Hecha; `init`, `review`, `package` son stubs (error "no implementado", código 1) | ✅ 05.1, ⏸ 05.2 (A), ✅ 05.3, ✅ 05.4 |
| HU-CLI-06 Idioma | Hecha para mensajes de la CLI; el contenido generado sigue solo en español | ✅ 06.1–06.3 |

### 4.3 Ingesta (`docs/spec/12-modulo-ingesta-de-codigo.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-ING-01 Copia aislada | Hecha (commit con `git archive`, no `worktree add`, para no tocar `.git` del dev) | ✅ 01.1 (2 modos locales; el remoto es HU-CLI-02), ✅ 01.2, ✅ 01.3 |
| HU-ING-02 Submódulos y LFS | Hecha | ✅ 02.1–02.3 |
| HU-ING-03 Identidad | Hecha | ✅ 03.1–03.3 |
| HU-ING-04 Limpieza y límites | Hecha | ✅ 04.1, 04.2 |

Nota: `git archive` omite archivos `export-ignore` de `.gitattributes`.

### 4.4 Análisis (`docs/spec/13-modulo-analisis.md`) — todo pendiente

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-ANA-01 Detección de stack | Hecha (`internal/analysis/stack`, reglas en `adapters/stack`) | ✅ 01.1–01.4 |
| HU-ANA-02 Introspección | Pendiente | ❌ 02.1–02.3 |
| HU-ANA-03 OpenAPI | Hecha (`internal/analysis/openapi`; el endpoint del sistema en ejecución llega con HU-ANA-02) | ✅ 03.1–03.3 |
| HU-ANA-04 tree-sitter | Hecha (`internal/analysis/{adapter,treesitter}`, reglas en `adapters/{laravel,spring,react}`) | ✅ 04.1a, 04.1b, 04.2, 04.3 |
| HU-ANA-05 Extractor LLM | Hecha (`internal/analysis/llmextract`; se activa con `GeneratorDeps.LLM`, la CLI aún no lo pasa por HU-CLI-01) | ✅ 05.1–05.3 |
| HU-ANA-06 Reglas extensibles | Hecha salvo la extracción de rutas de F-UNK (BL-004); `bunji adapters`, carpeta del usuario | ✅ 06.2, 06.3; ◐ 06.1 (detección sí, rutas no: falta la gramática Ruby) |

### 4.5 Ejecución (`docs/spec/14-modulo-ejecucion-sandbox.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-EJE-01 Compose del proyecto | Hecha | ✅ 01.1–01.3 (F-CMP) |
| HU-EJE-02 Railpack | Hecha (CLI `railpack prepare` + `docker buildx build`; `--env` pasa como secrets de BuildKit) | ☁ 02.1, ☁ 02.2 (F-LAR), ☁ 02.3 (F-RS) |
| HU-EJE-03 Agente de reparación | Hecha en `cascade` (`LLMRepairer`); falta cablearla en la CLI con HU-CLI-01 (necesita la pasarela real) | ✅ 03.1–03.4 con lanzador simulado; ☁ con Docker real |
| HU-EJE-04 Flujo asistido | Hecha (preguntas tipadas: variable, version, command, build_variable, service, choice; también ante fallo de arranque) | ✅ 04.1–04.3 (F-INC) |
| HU-EJE-05 Receta | Hecha (`.bunji/recipe.yml` del dev o `execution/recipe.yml` del espacio de trabajo; hash de lockfiles) | ☁ 05.1–05.4 |
| HU-EJE-06 Entorno y salud | Hecha (APP_KEY Laravel `base64:`, salud sin 5xx, logs) | ☁ 06.1, ☁ 06.2, ✅ 06.3 |
| HU-EJE-07 Procesos en segundo plano | Hecha (procesos como servicios, `sandbox.Scheduler` con reloj inyectado, pendientes `undeclared_process`) | ✅ 07.3; ☁ 07.1, 07.2 (escritas, no corridas: F-LAR no se construye en la nube) |
| HU-EJE-08 Frontend al sandbox | Hecha (gateway Caddy de mismo origen, `strip_origins`) | ✅ 08.1–08.3 |
| HU-EJE-09 Aislamiento | Hecha en el render y el barrido (`sandbox.Isolation`, `Sweep`); falta el contenedor de simuladores y correr las I | ✅ U 09.1–09.3 · I escritas, sin correr (Docker) |

Docker se usa por CLI (`docker compose`, `docker buildx`), no con `moby/moby/client` (decisión en
`docs/bitacora/execution.md`).

### 4.6 Datos ficticios (`docs/spec/15-modulo-datos-ficticios.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-DAT-01 Esquema real | Hecha (migración tipada, `seed/schema.json`, conexión a la base del sandbox forzada) | ✅ 01.1–01.3 en U; ☁ las I de F-LAR (escritas, no corridas) |
| HU-DAT-02 Seeders y factories | Hecha | ☁ 02.1–02.3 (en el run #20 de CI el paquete `internal/seed` pasó) |
| HU-DAT-03 Sintéticos | Hecha (`internal/seed/synth`; cableado al CLI con HU-CLI-01) | ✅ U 03.1–03.5 · I con PostgreSQL real escrita, sin correr |
| HU-DAT-04 Usuarios por rol | Hecha | ☁ 04.1, ✅◐ 04.2 (A: login por la interfaz en f-demo; variantes F-LAR/F-RS ☁), ☁ 04.3 |
| HU-DAT-05 Plantilla y clonación | Hecha (`internal/dbclone`; uso desde `replica` en H8) | ✅ U 05.1–05.4 · I con PostgreSQL/MySQL escritas, sin correr |

### 4.7 Simuladores (`docs/spec/16-modulo-simuladores.md`) — HU-SIM-01 a 05 hechas

HU-SIM-01 a 05 hechas en código, con la etapa `simulators` antes de `execution`, el ejecutable `cmd/bunji-sim` (DNS y proxy
dentro de la red interna) y la imagen `bunji-sim:<versión>`. La cascada declara `oidc` y `s3` desde el `.env.example`. Las I con
Docker real de SIM-01, SIM-02/05 y SIM-03 pasan. Los fixtures F-OAU, F-2FA y F-EXT existen. Pendiente: sus pruebas A (Docker
con Railpack, BL-005), el `iss` de los tokens del login y marcar la integración no disponible en el modelo (H7). Detalle en
`docs/bitacora/simulators.md`.

### 4.8 Exploración (`docs/spec/17-modulo-exploracion.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-EXP-01 Recorrido por rol | Hecha | ✅◐ 01.1–01.4 en f-demo (la spec dice F-LAR; variantes F-LAR ☁) |
| HU-EXP-02 Estados | Pendiente | ❌ 02.1–02.4 |
| HU-EXP-03 Sondeo de validaciones | Pendiente (por eso no se capturan mensajes reales de error) | ❌ 03.1–03.3 |
| HU-EXP-04 Destructivas / reproducible | Pendiente | ❌ 04.1, 04.2 |
| HU-EXP-05 Fallos | Hecha | ✅ 05.1, 05.2 (F-INC), ✅◐ 05.3 (f-demo); "inaccesible" solo si otra fuente declara rutas (no hay análisis) |
| HU-EXP-06 Evidencia | Hecha | ✅ 06.1, 06.2, ✅◐ 06.3 (con el POST del login; "guardar cliente" necesita HU-EXP-03) |
| HU-EXP-07 Uso acotado del LLM | Pendiente | ❌ 07.1–07.3 |
| HU-EXP-08 Límites | Pendiente (hay un tope simple de estados/tiempo) | ❌ 08.1, 08.2 |
| HU-EXP-09 Contenido como dato | Hecha | ✅◐ 09.1 (nota inyectada en f-demo; F-INJ no existe) |

Driver: chromedp con `chromedp/headless-shell` por digest en la red del proyecto (remote allocator). Corrección
necesaria: el servicio `app` choca con HSTS de `.app`; el lanzador resuelve el servicio a IP y desactiva
upgrades a HTTPS (`docs/bitacora/explore.md`).

### 4.9 Modelo del sistema (`docs/spec/18-modulo-modelo-del-sistema.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-MOD-01 Esquema versionado | Hecha | ✅ 01.1–01.3 |
| HU-MOD-02 Hechos con evidencia | Hecha | ✅ 02.1–02.3 |
| HU-MOD-03 Reconciliación | Hecha | ✅ 03.1, 03.2 |
| HU-MOD-04 Consultas | Hecha | ✅ 04.1–04.4 |
| HU-MOD-05 Serialización determinista | Hecha | ✅ 05.1, ⏸ 05.2, ✅ 05.3 |

Pendiente ligado: el **modelo publicado** (sin pantallas ocultas ni código fuente, sección "Modelo publicado")
no existe; lo produce `review` (`Applier.Apply`). Hoy la réplica sirve el modelo completo.

### 4.10 Revisión (`docs/spec/19-modulo-revision.md`) — todo pendiente

HU-REV-01 ❌ 01.1–01.3 · HU-REV-02 ❌ 02.1, ⏸ 02.2, ⏸ 02.3 · HU-REV-03 ❌ 03.1–03.2 · HU-REV-04 ❌ 04.1 ·
HU-REV-05 ❌ 05.1–05.2. Comando `review` es stub.

### 4.11 Empaquetado y despliegue (`docs/spec/20-modulo-empaquetado-y-despliegue.md`) — todo pendiente

HU-EMP-01 (`internal/manifest`, D-01) ❌ 01.1–01.3 · HU-EMP-02 ❌ 02.1–02.3 · HU-EMP-03 ❌ 03.1–03.3 ·
HU-EMP-04 ❌ 04.1–04.3 · HU-EMP-05 ❌ 05.1–05.2 · HU-EMP-06 posterior al MVP.

### 4.12 Servidor de réplica (`docs/spec/21-modulo-servidor-de-replica.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-REP-01 a 06 (sesión por enlace con base clonada, aislamiento, reinicio, rol, máximo de sesiones, inactividad) | **Pendiente**: el MVP usa **una sesión compartida** | ❌ 01.1–06.3 |
| HU-REP-07 Indicadores | Hecha | ✅ 07.1, ⏸ 07.2 (F-EXT/simuladores), ✅ 07.3 |
| HU-REP-08 Widget inyectado | Hecha (ReverseProxy + ModifyResponse, WebSocket) | ✅ 08.1–08.3 |
| HU-REP-09 OAuth en la réplica | Pendiente | ❌ 09.1, 09.2 |
| HU-REP-10 Token | Hecha (SQLite, revocación, 429, básica 401) | ✅ 10.1–10.4 |
| HU-REP-11 Docker restringido | Pendiente (socket-proxy, runc endurecido, gVisor) | ❌ 11.1–11.4 |

### 4.13 Agente (`docs/spec/22-modulo-agente.md`)

| HU | Estado | Pruebas |
| --- | --- | --- |
| HU-AGE-01 Guía con resaltado | Hecha | ✅ 01.1–01.3 |
| HU-AGE-02 Verificación de la guía | Pendiente | ❌ 02.1–02.3 |
| HU-AGE-03 Explicar | Hecha | ✅◐ 03.1 (U sobre el modelo de F-LAR; f-demo no captura mensajes, falta HU-EXP-03), ✅ 03.2, ✅ 03.3 |
| HU-AGE-04 Veracidad | Hecha | ✅ 04.1, ✅ 04.2, ✍ 04.3 (E) |
| HU-AGE-05 Visibilidad | Pendiente (depende de revisión) | ❌ 05.1–05.3 |
| HU-AGE-06 Idioma | Pendiente | ✍ 06.1 (E), ❌ 06.2 |
| HU-AGE-07 Límites de uso | Pendiente | ❌ 07.1, 07.2 |
| HU-AGE-08 Inyecciones | Hecha | ✍ 08.1–08.3 (E) |
| HU-AGE-09 Conversación por sesión | Pendiente | ❌ 09.1–09.3 |
| HU-AGE-10 Salida segura | Hecha (markdown-it html:false + DOMPurify, CSP) | ✅ 10.1, 10.2 |

### 4.14 Regeneración (`docs/spec/23-modulo-regeneracion.md`) — todo pendiente

HU-REG-01 ❌ 01.1–01.2 · HU-REG-02 ❌ 02.1–02.4 · HU-REG-03 ❌ 03.1–03.2 · HU-REG-04 ❌ 04.1–04.2.

### 4.15 Fixtures (`docs/spec/10-convenciones-…`, tabla "Fixtures")

Existen: **f-demo** (Node/Express CRM, demo del MVP, D-13), **f-cmp**, **f-inc**, **f-lar** (esqueleto
`laravel/laravel` v13.11.0 + app; `model.json` y `model-resources/` hechos a mano), **f-rs** (Vite React +
Spring Boot). Faltan: F-OAU, F-2FA, F-EXT, F-NOS, F-SUB, F-PRV, F-UNK, F-INJ.

## 5. Bloqueos y problemas abiertos

Detalle: `docs/bitacora/bloqueos.md` y `docs/spec/07-registro-de-problemas.md`.

| ID | Descripción | Acción sugerida |
| --- | --- | --- |
| BL-001 | En la sesión en la nube, Composer no descarga de GitHub (403) | Ejecutar pruebas F-LAR en CI o en una máquina con red normal |
| BL-002 | En la nube, Maven/Java no confía en el proxy TLS | Igual que BL-001 |
| BL-003 | `cmd/bunji-replica` no puede usar el paquete raíz `i18n/`; textos duplicados en `internal/replica/locales` | El dueño decide: ampliar D-01, mover el embed a `internal/i18n`, o mantener |
| RP-09 | Umbrales de fidelidad, cobertura, costo y tiempo | Medir en H10 |
| RP-15…21 | Hallazgos de P1: servicios no declarados, salud con falsos positivos, datos no SQL, reproducibilidad, versiones sin fijar, script `start` de desarrollo, `JAVA_HOME` de mvnw | Diseñar en sus historias |
| RP-22 | Laravel y Spring sin validar en P1 | Validar en H10 |
| RP-23 | Railpack exige el almacén de imágenes de containerd (`mergeop`) | Detectarlo y explicarlo al dev en `execution` |

## 6. Entorno de trabajo

### 6.1 En la máquina del dev o en CI

Docker con Compose v2 y Buildx **con el almacén de imágenes de containerd** (`"features":{"containerd-snapshotter":true}`
en `/etc/docker/daemon.json`), Go ≥ 1.26, git, Railpack 0.43.0 en el PATH, Node para `npm ci` en `web/widget`.

### 6.2 En la sesión en la nube de Claude Code (lo que se usó)

- `dockerd` no arranca solo: `nohup dockerd &` y esperar `docker info`.
- La salida a internet va por un proxy que inspecciona TLS y solo hace túneles HTTPS en `127.0.0.1:<puerto>`
  (`$HTTPS_PROXY`). Los contenedores no lo ven: se usó un reenvío TCP propio (programa Go de ~25 líneas que
  escucha en `172.17.0.1:3128` y copia hacia `$HTTPS_PROXY`), más el CA `/root/.ccr/ca-bundle.crt`.
- Las pruebas I/A del producto activan ese ajuste solo vía variables: `BUNJI_TEST_BUILD_PROXY=http://172.17.0.1:3128`,
  `BUNJI_TEST_BUILD_CA=/root/.ccr/ca-bundle.crt` (`internal/execution/executiontest`), y
  `BUNJI_TEST_CHROMIUM=/opt/pw-browsers/chromium` para usar el Chromium local en lugar del contenedor.
- El disco de la sesión se llena con la caché de BuildKit: `docker builder prune -af` cuando pase de ~15 GB.
- Docker Hub puede responder 429: reintentar más tarde.
- Acciones que los permisos de la sesión **bloquearon** (no intentar rodearlas): espejos de Composer,
  inyectar el truststore Java del host en contenedores.

## 7. Qué falló o quedó mal (y por qué)

1. **CI rojo (run #20, commit `e48570b`)**: jobs I y A fallan; el final del log no muestra el paquete. Pasan
   replica, seed (F-LAR), pipeline, model. Antes se corrigieron: Railpack extraído en `/tmp/railpack` (choca con
   su caché, commit `fb65b25`) y falta del almacén containerd (`mergeop`, commit `e48570b`). **Siguiente paso:**
   abrir https://github.com/camtordev/Bunji/actions/runs/41352896147, buscar `--- FAIL`, corregir. Sospechosos:
   `internal/execution` (F-RS/F-INC) o `internal/explore`.
2. **Reanudación con sistema apagado:** si `generate` se reanuda y la etapa `execution` se reutiliza, el sistema
   no está corriendo y `explore` falla. Arreglo: que `execution` no sea reutilizable sin relanzar (marcar su
   salida como "proceso vivo" o relanzar desde la receta antes de `explore`) — `internal/pipeline`, HU-ORQ-03.
3. **Una sola sesión compartida en la réplica** (decisión del MVP): todos los visitantes comparten datos.
4. **Sin modelo publicado:** la réplica expone el modelo completo (incluye evidencias de código). Riesgo AM-06
   (`docs/spec/06-modelo-de-amenazas.md`).
5. **Falta `schemas/generate.schema.json`** para `generate --json`.
6. **Proceso:** los agentes en paralelo costaron ~130–150 mil tokens cada uno; el presupuesto (≈60 USD) se agotó
   en H1–paso 4. Lección: un agente por vez con instrucciones acotadas y archivos permitidos explícitos.
7. **Errores operativos cometidos y corregidos:** un `git revert` falló sin aviso y un `--amend` reescribió un
   commit local (se restauró con `git reset --soft` al remoto antes de subir); el clon completo de Composer
   llenó el disco (~20 GB).

## 8. Qué hacer a continuación (orden recomendado; el plan detallado por módulo está en `docs/plan-de-implementacion.md`)

Con D-14 todo lo listado aquí es parte del MVP. Los puntos 1–5 cierran lo construido; del 6 en adelante,
seguir el orden de hitos del plan (H2 → H10) completando las historias pendientes de cada uno.


1. **CI en verde** (CLAUDE.md, "Orden de trabajo" 5). Corregir el fallo del run #20; confirmar las ☁.
2. **Pruebas E** con la key en `BUNJI_LLM_KEY` y modelo en `config.yml`: `go test -tags eval ./internal/agent/...`
   (T-AGE-04.3, 06.1, 08.1–08.3). Ajustar el prompt del agente si fallan (sin tocar los criterios).
3. **Demo manual** con f-demo (sección 9).
4. **BL-003**: pedir decisión al dueño y aplicarla.
5. **Defecto de reanudación** (7.2) y **HU-CLI-01** completa (validar key y modelo antes de las etapas).
6. **Para entregar a un cliente real:** HU-DAT-05 (`internal/dbclone`) + HU-REP-01…06 (sesiones aisladas),
   HU-REV-01…05 (modelo publicado y `review.yml`), HU-EMP-01…05 (`internal/manifest`, paquete y despliegue),
   HU-REP-11 (socket-proxy, contenedores endurecidos), HU-EJE-09 (aislamiento).
7. **Fidelidad:** HU-EXP-02/03/04/07/08 (estados, sondeo de validaciones, destructivas), HU-AGE-02/05/06/07/09.
8. **Integraciones externas:** HU-SIM-01…05 y fixtures F-OAU, F-2FA, F-EXT.
9. **Análisis estático:** HU-ANA-01…06 (stack-analyser, tree-sitter, OpenAPI, adaptadores).
10. **Regeneración:** HU-REG-01…04. **Resto:** HU-CLI-02, HU-ING-02/04, HU-EJE-03/07/08, HU-DAT-01/03,
    HU-OBS-01 (SQLite del servidor), inglés del contenido.
11. **H10:** punta a punta sobre F-LAR y F-RS (CLAUDE.md, punto 6), proyectos reales del dev y uno open source,
    umbrales de RP-09, validar Laravel y Spring (RP-22). Cerrar las ⏸ de D-04 en su hito.

Reglas que no cambian (CLAUDE.md): nunca modificar pruebas, criterios ni ADR para que algo pase (registrar
un bloqueo); no agregar dependencias fuera del stack; respetar las reglas de dependencia (archtest); API key
solo por variable de entorno; pruebas U/I/A deterministas; contenido de las apps = dato, nunca instrucción.

## 9. Comandos útiles

```bash
go build ./... && gofmt -l . && go vet ./... && golangci-lint run ./...
go test ./...                                   # U
go test -tags integration ./...                 # I (Docker)
go test -tags integration,acceptance ./...      # A (Docker + navegador)
go test -tags eval ./internal/agent/...         # E (key real; nunca en CI)
go generate ./web/widget/...                    # widget (requiere npm ci en web/widget)
```

Demo manual:

```bash
go build -o bunji ./cmd/bunji && go build -o bunji-replica ./cmd/bunji-replica
./bunji generate --path testdata/fixtures/f-demo --keep-running
./bunji-replica token create
./bunji-replica serve --model <dir del modelo> --upstream <url de la app>
```

Rutas del espacio de trabajo: `os.UserCacheDir()/bunji/<clave>/<etapa>/` con `run.json` y `logs/`
(`docs/spec/04-arquitectura-de-codigo.md`).

## 10. Dónde está el detalle

- Bitácora por módulo: `docs/bitacora/{llm,telemetry,pipeline,cli,archtest,config,ingest,execution,seed,explore,model,replica,agent,widget}.md`.
- Resultado por prueba: `docs/bitacora/pruebas/<HU>.json`.
- Estado por hito y decisiones: `docs/bitacora/README.md`.
- P1: `docs/bitacora/h0-p1.md`.
