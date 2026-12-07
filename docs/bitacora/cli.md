# Módulo `cli` + `i18n` (H1: HU-CLI-05 y HU-CLI-06)

## Historias y pruebas

| Prueba | Tipo | Resultado |
| --- | --- | --- |
| T-CLI-05.1 | U | pasa |
| T-CLI-05.2 | A | diferida (D-04: necesita F-CMP y F-INC) |
| T-CLI-05.2-U (complementaria) | U | pasa: mapeo de errores a 0/1/2/3 y códigos reales de `Run` |
| T-CLI-05.3 | U | pasa: `status --json` y `cost --json` validados contra `schemas/` |
| T-CLI-05.4 | U | pasa |
| T-CLI-06.1 | U | pasa |
| T-CLI-06.2 | U | pasa |
| T-CLI-06.3 | U | pasa |

Detalle en `pruebas/HU-CLI-05.json` y `pruebas/HU-CLI-06.json`.

## Paquetes y archivos

- `i18n/`: `es.yaml`, `en.yaml` (claves planas), `i18n.go` (`go:embed`), `doc.go`, `i18n_test.go`.
- `internal/i18n/`: `i18n.go` (Catalog, New, opciones, errores), `load.go` (lectura de archivos), `catalog_test.go`.
- `internal/cli/`: `cli.go` (códigos, errores, interfaces, `New`, `Run`, `ExitCodeFor`), `errors.go`, `keys.go`,
  `root.go` (árbol Cobra, `--lang`), `help.go` (ayuda traducida), `status.go`, `cost.go`, `output.go`, `progress.go`.
- `internal/cli/clitest/`: `StatusStub`, `CostStub`, `Terminal`.
- `cmd/bunji/`: `main.go` (cableado, contexto con señales, `os.Exit`), `main_test.go`.

## API exportada

- `i18n.Files() fs.FS`: archivos de traducción embebidos.
- `internal/i18n`: `New(fs.FS, ...Option) (*Catalog, error)` (un idioma por archivo `<código>.yaml|.yml`);
  `WithFallback(lang)`; `DefaultFallback = "es"`; `Catalog.T(lang, key, args...)` (idioma → respaldo → la clave);
  `Languages()`, `Has(lang)`, `Keys(lang)`; errores `ErrNoLanguages`, `ErrInvalidFile`, `ErrDuplicateLanguage`,
  `ErrUnknownLanguage`. No importa ningún módulo de dominio (D-01).
- `internal/cli`:
  - `ExitCode` y `ExitOK`=0, `ExitUsage`=1, `ExitTargetSystem`=2, `ExitBudgetExhausted`=3.
  - Centinelas `ErrUsage`, `ErrTargetSystem`, `ErrBudgetExhausted`, `ErrNotImplemented`, `ErrNoData`;
    `ExitCodeFor(err)` con prioridad presupuesto > sistema objetivo > uso.
  - `UserError{Key, Args, Err}`: error con mensaje traducible; la causa decide el código.
  - Interfaces `StatusSource.Status(ctx)`, `CostSource.Cost(ctx)`, `Translator` (T, Has, Languages).
  - `Deps`, `New(Deps) *App`, `App.Run(ctx, args) ExitCode`.
  - `NewProgress(w, interactive, tr, lang)`, `Progress.Handle(pipeline.Event)`, `Progress.Consume(ctx, <-chan pipeline.Event)`.

## Integraciones

- `pipeline.RunStatus` y `pipeline.Event` (solo lectura); `telemetry.CostReport` (solo lectura).
- `schemas/status.schema.json` y `schemas/cost.schema.json` (de otros módulos) validan la salida `--json`.

## Decisiones (dentro del margen de la especificación)

- `init`, `generate`, `review` y `package` devuelven `ErrNotImplemented` con mensaje traducido y código 1.
- Todo error sin clasificar (incluida la cancelación por señal) termina con código 1.
- `--lang` se lee antes de Cobra para construir la ayuda en ese idioma; idioma inexistente = error de uso.
  Idioma por defecto en `main`: `es`.
- La ayuda de Cobra se reemplaza por una función de uso traducida; se desactiva el comando `completion`.
- `--json` escribe solo JSON en la salida estándar; los mapas y listas nulos salen como `{}` / `[]`.
- El progreso solo se imprime en terminal interactiva; la duración sale de las horas de los eventos (sin reloj real).
- Sin fuente de estado o de consumo inyectada, `status`/`cost` informan "no hay datos" (código 1).

## Problemas

- Cobra no aplica `SuggestionsMinimumDistance` fuera de su propio error: se fija en 2.
- pflag alinea por bytes: los marcadores de opciones son ASCII (`idioma`) para no desalinear la ayuda.
- Textos residuales en inglés de Cobra/pflag: "Unknown help topic" y el detalle de errores de opciones
  (p. ej. `unknown flag: --x`), envuelto en un mensaje traducido.
- Pendiente para el coordinador: cablear en `main` las implementaciones de `StatusSource` (lectura de `run.json`)
  y `CostSource` (agregación de telemetría), y `Progress` con el orquestador cuando exista `generate`.

## HU-CLI-01: validar el LLM antes de las etapas (Paso H2)

- `cli.LLMCheck(llm.Deps)` construye la pasarela de `config.yml` y hace una llamada mínima por modelo configurado
  (`llm.Client.Validate`). `generate` la llama justo después de cargar la configuración y antes de crear el pipeline:
  si falla, no se registra ninguna etapa (no hay `run.json`) y el código de salida es 1.
- Mensajes (es/en): key ausente (nombra la variable), key rechazada (nombra el proveedor), modelo desconocido (proveedor y
  modelo) y proveedor inalcanzable. Ninguno incluye la key.
- Sin `llm.provider` configurado no hay nada que validar y la validación se omite: hoy el pipeline funciona sin LLM y
  validar ahí tapaba errores más claros (T-CLI-03.4).
- `Deps.CheckLLM` nil omite la validación (las pruebas de otras historias); `cmd/bunji` lo cablea.
- Limitación: la configuración rellena `api_key_env` con `OPENAI_API_KEY` si falta, así que un servidor local compatible
  con OpenAI que no use key obliga a definir esa variable aunque sea con un valor cualquiera.
- Pruebas: T-CLI-01.1 (I), 01.2 a 01.6 (U) y una de "sin proveedor". Detalle en `pruebas/HU-CLI-01.json`.


## HU-CLI-02 · Proyecto remoto

- `generate --url <url> --ref <commit|rama|tag>`: `--url` exige `--ref` y excluye `--path` (error de uso, código
  1, antes de ejecutar nada). La URL sin credenciales aparece en los mensajes (`NormalizeRepoURL`).
- Mensajes distintos para referencia inexistente (código 1), red y autenticación (`cli.error.remote_network`,
  `cli.error.remote_auth`, es/en).
- Con `--url` se usa la configuración por defecto (ver bitácora de `ingest`). Pruebas: T-CLI-02.1–02.5 en
  `internal/ingest/remote_integration_test.go` y `internal/cli/remote*_test.go`; resultados en
  `docs/bitacora/pruebas/HU-CLI-02.json`.
