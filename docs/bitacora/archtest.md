# Bitácora — `internal/archtest` e integración continua (H1)

Fuentes: `docs/spec/05-reglas-de-codigo.md` (T-COD-01.1 a 01.3), `docs/spec/04-arquitectura-de-codigo.md`
(reglas de dependencia), ADR-002, ADR-016, ADR-030 y `docs/spec/09-plan-de-entrega.md` (H1: GitHub Actions y
prueba de reglas de dependencia).

## Qué verifica

1. **Largo de archivos no Go.** Los archivos `.ts`, `.tsx`, `.yaml` y `.yml` tienen como máximo 500 líneas,
   contando todas (blancas y comentarios incluidos; una última línea sin salto también cuenta). Quedan fuera:
   - los directorios `testdata/`, `schemas/` y `spikes/` (excepciones de la especificación), en cualquier
     nivel, igual que las exclusiones por ruta de `.golangci.yml`;
   - `node_modules/`, `.git/` y `.claude/` (dependencias, control de versiones y herramientas; no son
     código del producto);
   - los archivos generados: los que tienen `Code generated … DO NOT EDIT.` en un comentario (`//`, `#` o
     `/* */`) del bloque inicial de líneas en blanco y comentarios.
   `.github/workflows/ci.yml` sí se verifica.
2. **Reglas de dependencia** sobre el grafo de paquetes que da `go list`:
   - `replica-deps`: `cmd/camtidev-replica` (y sus subpaquetes) solo depende, **transitivamente**, de
     `replica`, `agent`, `model`, `llm`, `telemetry`, `config`, `dbclone`, `manifest` e `i18n`. Cualquier
     otro paquete del módulo (p. ej. `seed`, `pack`, `pipeline`, `archtest`, `cmd/camtidev`, `ee/…`) es
     incidencia; la biblioteca estándar y las dependencias externas no se restringen.
   - `ee-imports`: ningún paquete fuera de `ee/` importa `ee/` (importación directa; una indirecta se reporta
     en el paquete que importa `ee/` directamente). `eecompat` no cuenta como `ee/`.
   - `model-isolation`: `model` no importa ningún otro módulo de dominio.
   - `shared-isolation`: `dbclone`, `manifest` e `i18n` no importan otro módulo de dominio, salvo
     `manifest` → `model`.

   Los subpaquetes pertenecen a su módulo (`internal/llm/anthropic` es `llm`, `internal/llm/llmtest` también).
   Módulos de dominio: los 20 `internal/<x>` del árbol de arquitectura (`cli`, `config`, `ingest`,
   `analysis`, `execution`, `seed`, `simulators`, `explore`, `model`, `review`, `pack`, `replica`, `agent`,
   `regen`, `pipeline`, `llm`, `telemetry`, `dbclone`, `manifest`, `i18n`); `archtest` es herramienta.

## Historias y pruebas

No es una historia HU propia: cubre las pruebas T-COD-01.x de "Reglas de código" y el entregable de H1
"GitHub Actions" y "prueba de reglas de dependencia". Detalle en [`pruebas/T-COD-01.json`](pruebas/T-COD-01.json).

| Prueba | Resultado | Evidencia |
| --- | --- | --- |
| T-COD-01.1 | Parcial (local) | `golangci-lint run ./...` → 0 issues, con aviso de tipado en `internal/cli` (otro agente a medio escribir). La ejecución que cuenta es el job `lint` de CI, aún sin push. `./internal/archtest/...` → 0 issues |
| T-COD-01.2 | Pasa | 7 casos: un `.ts`, `.tsx`, `.yaml` o `.yml` de 501 líneas en un árbol temporal hace fallar la verificación del repositorio; 7 casos de borde y exclusión pasan |
| T-COD-01.3 | Pasa | Archivos generados de 800 líneas (TS, YAML tras licencia, TSX con `/* */`) sin incidencias; 6 casos de detección de la cabecera |

Pruebas de las reglas de dependencia (la especificación no les da ID; los casos llevan el nombre de la regla):

| Prueba | Casos | Resultado |
| --- | --- | --- |
| `TestCheckDependencies` | 18 grafos sintéticos: cada regla con casos que pasan y que fallan (directo, transitivo, subpaquete, prefijo parecido) | Pasa |
| `TestDomainModule` | 6 rutas: subpaquete, `archtest`, desconocido, `cmd`, otro módulo | Pasa |
| `TestLoadGraphFeedsTheRules` | Módulo temporal con fuentes Go reales: sin tags → `model-isolation` + `replica-deps` (seed vía replica); con `ee` → además `ee-imports` y `replica-deps` por `ee/tenancy` | Pasa |
| `TestRepositoryDependencies` | Repo real con tags por defecto y con `ee,integration,acceptance,eval` | Pasa (sin incidencias) |
| `TestRepositoryFileLengths` | Repo real | Pasa (sin incidencias) |

Se comprobó por mutación que las pruebas detectan fallas: permitir cualquier importación en los módulos
aislados hace fallar 5 casos y subir el límite a 501 hace fallar los 7 casos de T-COD-01.2 y la prueba de la
marca tras código. Comandos: `gofmt -l internal/archtest` (vacío), `go vet ./internal/archtest/...`,
`go test ./internal/archtest/...` (ok, ~0,8 s) y `golangci-lint run ./internal/archtest/...` (0 issues).

## Archivos creados

| Archivo | Responsabilidad |
| --- | --- |
| `internal/archtest/doc.go` | Comentario del paquete |
| `internal/archtest/archtest.go` | `Finding`, identificadores de regla, `MaxFileLines`, errores centinela, `ModuleRoot`, `ModulePath` |
| `internal/archtest/deps.go` | `Package`, `Graph`, `CheckDependencies` y las cuatro reglas |
| `internal/archtest/golist.go` | `LoadGraph`: grafo real con `go list` |
| `internal/archtest/filelen.go` | `File`, `CheckFileLengths`, `CollectFiles`, detección de generados y conteo de líneas |
| `internal/archtest/deps_test.go` | Tablas sintéticas de las reglas de dependencia |
| `internal/archtest/filelen_test.go` | T-COD-01.2 y T-COD-01.3 |
| `internal/archtest/repo_test.go` | Verificación del repositorio real y prueba de punta a punta del cargador |
| `.github/workflows/ci.yml` | Integración continua |

## API exportada

- `type Finding struct { Rule, Subject, Detail string }` — una incidencia; `String()` la muestra como
  `regla: sujeto: detalle`.
- Constantes `RuleReplicaDeps`, `RuleEEImports`, `RuleModelIsolation`, `RuleSharedIsolation`, `RuleFileLength`
  y `MaxFileLines = 500`.
- `ErrNoModuleRoot`, `ErrNoModulePath` — errores centinela.
- `ModuleRoot(dir string) (string, error)` — sube desde `dir` hasta el primer directorio con `go.mod`.
- `ModulePath(root string) (string, error)` — lee la directiva `module` de `root/go.mod`.
- `type Package struct { ImportPath string; Imports, Deps []string }` y `type Graph struct { Module string;
  Packages []Package }` — el grafo con los campos de `go list -json`.
- `CheckDependencies(g Graph) []Finding` — función pura; aplica las cuatro reglas y ordena las incidencias.
- `LoadGraph(ctx, root, tags string) (Graph, error)` — ejecuta
  `go list -e -json=ImportPath,Imports,Deps [-tags …] ./...` en `root` con `GOPROXY=off` y `GOWORK=off`.
- `type File struct { Path string; Content []byte }`.
- `CheckFileLengths(files []File) []Finding` — función pura; filtra por extensión, directorio excluido y
  cabecera de generado, y reporta los que pasan de 500 líneas.
- `CollectFiles(fsys fs.FS) ([]File, error)` — recorre el árbol sin entrar a los directorios excluidos y lee
  solo los archivos verificables.

## Integraciones

Ninguna con otros módulos de dominio: `archtest` solo usa la biblioteca estándar y el comando `go`. La prueba
sobre el repo real ya incluye `internal/pipeline`, `internal/telemetry`, `internal/llm`, `internal/i18n` e
`internal/cli` tal como están hoy (sin incidencias).

## Decisiones dentro del margen de la especificación

- **`replica-deps` es transitiva** y las demás reglas son directas. Sin transitividad, `replica` → `seed` no
  lo detectaría ninguna regla y el binario del servidor contendría `seed`. En las reglas de aislamiento la
  importación directa basta: toda dependencia indirecta de dominio pasa por una directa de dominio (o por
  `ee/`, que cubre `ee-imports`).
- **`replica-deps` restringe todo el módulo**, no solo los módulos de dominio: "solo depende de" excluye
  también `cmd/camtidev`, `archtest`, `ee/` o un `internal/<x>` nuevo no listado.
- **Solo código de producción**: `go list` sin `-test`, así que los `_test.go` no cuentan para las reglas de
  dependencia. Los dobles de prueba en paquetes `<x>test` sí cuentan porque son paquetes normales.
- **Dos conjuntos de tags**: por defecto y `ee,integration,acceptance,eval`, para ver los archivos detrás de
  `//go:build ee` (ADR-002) y de los tags de prueba.
- **`go list -e`**: un paquete que aún no compila (trabajo en paralelo) no oculta las importaciones de los
  demás; la compilación la verifican `go build` y `go vet`. `GOPROXY=off` garantiza que la prueba U no use red.
- **`.yml` cuenta igual que `.yaml`** y las exclusiones se aplican por nombre de directorio en cualquier
  nivel, como las rutas excluidas de `.golangci.yml`.
- **Generados**: la marca solo vale en el bloque inicial de comentarios, como la convención de Go para
  `// Code generated … DO NOT EDIT.`; se acepta con `//`, `#` y `/*` porque YAML y TS los usan.
- **Sin `New(...)`**: el paquete no tiene estado ni dependencias que inyectar; sus funciones son puras salvo
  `LoadGraph`/`CollectFiles`, que reciben el contexto o el `fs.FS`. Sin variables globales (los conjuntos de
  módulos son `switch`), salvo los errores centinela.
- **T-COD-01.2 "internal/archtest falla"** se prueba literalmente: la misma función que verifica el repo real
  (`verifyFileLengths`) se ejecuta sobre el árbol temporal con un `testing.TB` que registra fallas.

## Integración continua (`.github/workflows/ci.yml`)

Se ejecuta en cada `push` y `pull_request` (ADR-030), con `permissions: contents: read`, sin secretos, y
cancela ejecuciones anteriores de la misma rama. Go se instala con `actions/setup-go@v6` desde `go.mod`
(`go-version-file`, con caché de módulos). Cuatro jobs en paralelo sobre `ubuntu-latest`:

| Job | Pasos |
| --- | --- |
| `lint` | `gofmt -l .` debe salir vacío (lista los archivos si no), `go build ./...`, `go vet ./...` y `golangci-lint` v2.15.0 fijado con `golangci/golangci-lint-action@v8` (`args: ./...`, usa `.golangci.yml`) — T-COD-01.1 |
| `unit` | `go test ./...` (pruebas U, incluida `internal/archtest`) |
| `integration` | `docker version` (falla pronto si no hay Docker) y `go test -tags integration ./...` |
| `acceptance` | `docker version` y `go test -tags integration,acceptance ./...` |

- Cada job ejecuta `go generate ./web/widget/...` solo si existe `web/widget/` (`hashFiles`); hoy no existe y
  el paso se omite.
- El tag `eval` nunca se usa: las pruebas E usan el LLM real y no corren en CI.
- `spikes/p1` es un módulo aparte; los patrones `./...` no lo incluyen.

## Problemas encontrados

- Al ejecutar la suite completa, `internal/llm` no compila (`undefined: newAnthropic`, `newOpenAI`) e
  `internal/cli` solo tiene archivos de prueba; son trabajo en curso de otros agentes. No afecta a
  `internal/archtest` (gracias a `go list -e`), pero T-COD-01.1 queda parcial hasta que la suite completa y CI
  estén en verde.
- Las versiones mayores de las acciones (`checkout@v5`, `setup-go@v6`, `golangci-lint-action@v8`) no se
  pudieron validar contra GitHub desde este entorno; se confirmarán en la primera ejecución de CI.
