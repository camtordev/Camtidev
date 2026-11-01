# Módulo `config`

Archivo de configuración del proyecto `.camtidev/config.yml` (HU-CLI-04) y modelo barato con respaldo
(CA-CLI-01.7).

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-CLI-04.1 | U | diferida (D-04, H6) | parcial: `TestCLI04_ValidFileApplied`, `cli` `TestCLI04_ValuesReachTheRun` |
| T-CLI-04.2 | U | pasa | `TestCLI04_InvalidTypeReportsLineAndField`, `cli` `TestCLI04_InvalidConfigStartsNoStage` |
| T-CLI-04.3 | U | pasa | `TestCLI04_UnknownFieldWarns`, `cli` `TestCLI04_UnknownFieldWarnsAndContinues` |
| T-CLI-04.4 | U | pasa | `TestCLI04_SecretValueWarns`, `cli` `TestCLI04_SecretWarns` |
| T-CLI-01.7 | U | pasa | `TestCLI01_FastModelFallback` (gateway real con proveedor simulado) |

- Extra: `TestCLI04_OtherErrors` (campo obligatorio, versión, ítem de lista, YAML mal formado, campo
  duplicado, nombre de variable de la key inválido), `TestLoad`, `TestHash`, `TestSchemaCopyInSync`.
- I en `cli`: `TestGenerateInvalidConfigIntegration` (config inválida: no se crea espacio de trabajo).
- Resultados en JSON: `pruebas/HU-CLI-04.json` (incluye T-CLI-01.7).

## Paquetes y archivos

- `internal/config/`: `doc.go`, `config.go` (tipos, `Load`, `Parse`, `Hash`, `LLMConfig`, `ModelFor`),
  `tree.go` (nodos YAML hacia instancia JSON con índice de líneas), `validate.go` (esquema embebido y
  clasificación de errores), `issues.go` (`Issue`, `ValidationError`, `Warning`), `secrets.go`,
  `config.schema.json` (copia embebida) y `config_test.go`.
- `schemas/config.schema.json`: JSON Schema 2020-12 publicado.

## API exportada

- `Config`, `LLM`, `Budget`, `Role`, `User`, `Seed`, `Process`, `Explore`: contenido del archivo.
- `Load(path) (Loaded, error)`: archivo ausente da `Default()` con `Found=false`; inválido da
  `*ValidationError`. `Parse(data)`: valida y decodifica.
- `Loaded{Config, Warnings, Found}`; `Path(root)`, `Dir`, `FileName`, `FormatVersion`, `DefaultLanguage`.
- `Config.Hash()`: SHA-256 del JSON canónico (orden fijo, mapas ordenados); componente de la clave.
- `Config.LLMConfig() llm.Config` y `Config.ModelFor(tier)`: sin `fast_model`, el nivel rápido usa
  `llm.model`.
- `Issue{Line, Field, Message}`, `ValidationError{Issues}` (coincide con `ErrInvalid`), `ErrRead`.
- `Warning{Kind, Field, Line}`, `WarningUnknownField`, `WarningSecret`; `Schema()`.
- `DefaultAnthropicKeyEnv`, `DefaultOpenAIKeyEnv`: variable de la key si falta `llm.api_key_env`.

## Integraciones

- `llm`: `LLMConfig` alimenta `llm.New`; probado con `llmtest`.
- `telemetry`: la detección de secretos reutiliza `telemetry.NewMasker` (mismos patrones que los logs).
- `cli`: `generate` carga el archivo antes de cualquier etapa, traduce errores (línea y campo) y
  advertencias; `ingest` recibe `Config.Hash()`.

## Decisiones

- Esquema estricto (`additionalProperties: false`, útil para editores); en Go los errores
  `additionalProperties` se convierten en advertencias y el resto en errores.
- El esquema se embebe con `go:embed` como copia en `internal/config/` (embed no sale del paquete);
  `TestSchemaCopyInSync` exige que sea idéntica a `schemas/config.schema.json`.
- Campos con nombres en snake_case: `version` (obligatorio, 1), `language`, `llm` (obligatorio:
  `provider`, `model`; opcionales `fast_model`, `base_url`, `api_key_env`), `budget.run_tokens`,
  `budget.stage_tokens`, `roles[].users[]{login, password}`, `exclude_paths`, `seed.commands`,
  `seed.rows_per_table`, `env`, `processes[]{name, command}`, `explore.max_states`,
  `explore.timeout_minutes`.
- Secreto = valor con forma de secreto (por patrón), no por nombre de campo: las contraseñas de los
  usuarios de prueba son esperadas y no advierten. La advertencia nunca repite el valor.
- El hash canónico se calcula sobre la configuración tipada: comentarios, formato y campos
  desconocidos no cambian la clave.
- Errores de sintaxis YAML: la línea sale del mensaje de `yaml.v3`.

## Problemas

- `propertyNames` de jsonschema/v6 informa la ubicación sin el objeto padre; se quitó del esquema
  (nombres de `env` no se validan por patrón).
