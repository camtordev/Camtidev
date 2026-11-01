# Arquitectura de código

Derivada de ADR-016 y ADR-021 a ADR-024. Los nombres de código están en inglés (ADR-023).

### Estructura del repositorio

```
camtidev/
├── cmd/
│   ├── camtidev/            # CLI de generación
│   └── camtidev-replica/    # servidor de réplica
├── internal/
│   ├── cli/          # comandos Cobra
│   ├── config/       # configuración del proyecto
│   ├── ingest/       # ingesta de código
│   ├── analysis/     # stack, introspección, OpenAPI, tree-sitter, extractor LLM
│   ├── execution/    # cascada, receta, sandbox
│   ├── seed/         # datos ficticios y plantilla
│   ├── simulators/   # proxy, DNS, simuladores declarativos
│   ├── explore/      # exploración con chromedp
│   ├── model/        # esquema, hechos, reconciliación, consultas
│   ├── review/       # decisiones de revisión
│   ├── pack/         # empaquetado y despliegue
│   ├── replica/      # sesiones, proxy inverso, inyección del widget
│   ├── agent/        # agente explicador
│   ├── regen/        # regeneración incremental
│   ├── pipeline/     # orquestador, artefactos, caché
│   ├── llm/          # pasarela LLM
│   ├── telemetry/    # logs y consumo
│   ├── dbclone/      # clonación y restauración de la base por sesión (compartido)
│   ├── manifest/     # manifiesto del paquete: tipos, lectura y verificación (compartido)
│   ├── i18n/         # cargador de las traducciones es/en de i18n/ (compartido)
│   └── archtest/     # reglas de dependencia y largo de archivos .ts, .tsx y .yaml
├── ee/               # funciones empresariales (//go:build ee)
├── adapters/         # reglas declarativas por framework
├── simulators/       # catálogo de simuladores (YAML)
├── schemas/          # JSON Schemas
├── web/widget/       # widget TypeScript + Preact
├── i18n/             # traducciones es/en
├── testdata/fixtures/ # F-LAR, F-RS, F-CMP...
├── spikes/p1/        # prototipo P1 (Fase 0): módulo Go propio y desechable, se borra al cerrar H0
└── docs/             # documentación es/en
```

**Reglas de dependencia, verificadas por una prueba automática en `internal/archtest` que inspecciona el grafo de paquetes:**

- `cmd/camtidev-replica` solo depende de `replica`, `agent`, `model`, `llm`, `telemetry`, `config`, `dbclone`, `manifest` e `i18n`. Nunca de `seed` ni de `pack`.
- Ningún paquete fuera de `ee/` importa `ee/`.
- `model` no importa ningún otro módulo de dominio.
- `dbclone`, `manifest` e `i18n` no importan ningún otro módulo de dominio, salvo que `manifest` puede importar `model`.

**Paquetes compartidos (D-01):** `internal/dbclone` tiene las primitivas para clonar y restaurar la base por sesión (PostgreSQL con `TEMPLATE`, copia de SQLite, volcado y restauración de MySQL y MariaDB según ADR-028); `Seeder.Clone` delega en él. `internal/manifest` tiene los tipos del manifiesto, su lectura y la verificación de hashes: `pack` lo usa para escribir y `replica` para verificar al arrancar (HU-EMP-01). `internal/i18n` carga las traducciones es/en de `i18n/`.

`spikes/` es un módulo Go aparte: queda fuera de estas reglas y de golangci-lint (ver Fase 0).

### Interfaces entre módulos

Cada módulo expone una interfaz pequeña y un constructor que recibe sus dependencias. Todas las operaciones reciben `context.Context` y devuelven errores tipados.

| Paquete | Interfaz | Responsabilidad |
| --- | --- | --- |
| `ingest` | `Ingestor.Materialize` | Fuente y referencia hacia copia aislada con clave de análisis |
| `analysis` | `Detector.DetectStack`, `Extractor.Extract` | Informe de stack; conjunto de hechos por fuente |
| `execution` | `Runner.Prepare`, `Runner.Start`, `Runner.Stop` | Receta; sistema en ejecución con sus direcciones |
| `seed` | `Seeder.Prepare`, `Seeder.Clone` | Plantilla de datos; base clonada por sesión (`Clone` delega en `dbclone`) |
| `simulators` | `Manager.Start`, `Manager.Log` | Red con proxy, DNS y simuladores; registro de llamadas |
| `explore` | `Explorer.Explore` | Grafo de estados, validaciones, fallos y evidencias |
| `model` | `Builder.Build`, `Store`, `Query` | Reconciliación; persistencia canónica; consultas del agente |
| `review` | `Applier.Apply`, `Applier.Pending` | Modelo publicado; pendientes de revisión |
| `pack` | `Packager.Package`, `Deployer.Deploy` | Paquete versionado; despliegue |
| `replica` | `SessionManager.Open`, `Reset`, `Close`, `Reap` | Ciclo de vida de sesiones |
| `agent` | `Agent.Ask` | Pregunta hacia flujo de eventos de respuesta (SSE) |
| `regen` | `Planner.Plan` | Diferencias entre versiones hacia plan de regeneración |
| `pipeline` | `Orchestrator.Run`, `Stage` | Ejecución de etapas, artefactos, caché y reanudación |
| `llm` | `Gateway.Complete` | Llamada con esquema de salida, presupuesto y reintentos |
| `telemetry` | `Logger`, `UsageRecorder` | Logs estructurados; consumo de tokens |

Cada etapa implementa `Stage`: nombre, artefactos de entrada, artefactos de salida y ejecución. El orquestador no conoce la lógica de ninguna etapa.

### Archivos en el repo del dev (`.camtidev/`, solo por comando explícito)

| Archivo | Contenido |
| --- | --- |
| `config.yml` | Versión, idioma por defecto, roles con usuarios de prueba, rutas excluidas, comandos de seed, filas por tabla, variables no secretas, procesos declarados, proveedor del LLM, `llm.model` (obligatorio, modelo potente), `llm.fast_model` (opcional, modelo barato; si falta se usa `llm.model`) y el nombre de la variable de entorno con la key (la key solo por variable de entorno), presupuesto y límites de exploración |
| `recipe.yml` | Clave de análisis, componentes (método de construcción, imagen por digest, comando, puerto), servicios, procesos, variable de la API del frontend, mapeo de columnas para datos sintéticos y respuestas del dev en el flujo asistido |
| `review.yml` | Por ID de pantalla, campo o flujo: visibilidad, mensaje del dev y textos editados por idioma |

Los tres se validan con su JSON Schema en `schemas/`.

### Espacio de trabajo (fuera del repo)

En el directorio de caché del usuario (`os.UserCacheDir`), una carpeta por clave de análisis con una subcarpeta por etapa (`ingest`, `analysis`, `execution`, `seed`, `explore`, `model`, `review`, `package`), los logs y un `run.json` con las marcas de tiempo de la ejecución.
