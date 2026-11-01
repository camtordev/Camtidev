# Módulo `llm` — pasarela LLM (H1)

## Historias y pruebas

| Historia | Prueba | Tipo | Resultado | Test |
| --- | --- | --- | --- | --- |
| HU-LLM-01 | T-LLM-01.1 | U | pasa | `TestLLM01_1_SameNormalizedResult` |
| HU-LLM-01 | T-LLM-01.2 | I | pasa | `TestLLM01_2_LocalOpenAICompatible` |
| HU-LLM-02 | T-LLM-02.1 | U | pasa | `TestLLM02_1_InvalidThenValid` |
| HU-LLM-02 | T-LLM-02.2 | U | pasa | `TestLLM02_2_AlwaysInvalid` |
| HU-LLM-03 | T-LLM-03.1 | I | pasa (parte `llm`) | `TestLLM03_1_BudgetCut` |
| HU-LLM-03 | T-LLM-03.2 | U | pasa | `TestLLM03_2_ExactSum` |
| HU-LLM-04 | T-LLM-04.1 | U | pasa | `TestLLM04_1_RateLimitThenSuccess` |
| HU-LLM-04 | T-LLM-04.2 | U | pasa | `TestLLM04_2_TimeoutRetried` |
| HU-LLM-04 | T-LLM-04.3 | U | pasa | `TestLLM04_3_AlwaysUnavailable` |
| HU-LLM-05 | T-LLM-05.1 | U | pasa | `TestLLM05_1_SamePromptSameAnswer` |
| HU-LLM-05 | T-LLM-05.2 | U | pasa | `TestLLM05_2_FailureModes` |
| HU-LLM-05 | T-LLM-05.3 | U | pasa | `TestLLM05_3_UnknownPrompt` |

Pruebas extra: `TestLLM01_ProviderErrors` (401/404 en ambos adaptadores, apoyo a T-CLI-01.2/01.3),
`TestLLM01_ConfigErrors` (variable de la key nombrada, apoyo a T-CLI-01.6), `TestCLI01_7_TierSelection`
(modelo barato con respaldo, apoyo a T-CLI-01.7), `TestLLM03_StageBudget`, `TestLLM04_PermanentNotRetried`,
`TestLLM02_InvalidSchema`. HU-LLM-06 queda fuera (posterior al MVP).

Comandos en verde: `gofmt -l`, `go vet`, `go test`, `go test -tags integration`, `go test -race`,
`golangci-lint run` (también con `--build-tags integration`). Detalle en `pruebas/HU-LLM-0N.json`.

## Paquetes y archivos

- `internal/llm`: `doc.go`, `llm.go` (interfaces, tipos, `New`), `config.go`, `errors.go`, `client.go`,
  `retry.go`, `budget.go`, `schema.go`, `clock.go`, `anthropic.go`, `openai.go`; pruebas `setup_test.go`,
  `adapters_test.go`, `schema_test.go`, `budget_test.go`, `retry_test.go`, `integration_test.go` (tag `integration`).
- `internal/llm/llmtest`: `doc.go`, `provider.go`, `clock.go`, `sleeper.go`, `recorder.go`, `provider_test.go`.

## API exportada

`llm`:
- `Gateway{Complete(ctx, Request) (Response, error)}`: interfaz única de los módulos.
- `Provider{Name(); Call(ctx, Call) (Result, error)}`: un protocolo de proveedor, una llamada sin reintentos.
- `UsageRecorder{Record(ctx, telemetry.UsageRecord) error}`: lo implementa `telemetry`.
- `Clock`, `Sleeper`, `Rand`: dependencias de tiempo y variación; `SystemClock`, `ClockSleeper` reales.
- `New(Config, Deps) (*Client, error)`: construye la pasarela; sin `Deps.Provider` crea el adaptador según
  `Config.Provider` (`ProviderAnthropic`, `ProviderOpenAI`) y lee la key solo de `Config.APIKeyEnv`.
- `*Client.Complete`: presupuesto → reintentos transitorios → validación de esquema con reintentos →
  registro de consumo por llamada. `Validate(ctx)`: llamada mínima por modelo configurado (HU-CLI-01).
  `Spent(stage)`: tokens de la ejecución y de la etapa. `Provider()`: nombre.
- Tipos: `Request{Stage, Session, Tier, System, Messages, Schema, MaxTokens}`, `Response{Text, JSON, Usage,
  Model, Provider}`, `Message`, `Role`, `Tier` (`TierStrong`, `TierFast`), `Usage`, `Call`, `Result`,
  `Config`, `Budget{RunTokens, StageTokens}`, `RetryPolicy{MaxAttempts, BaseDelay, MaxDelay, AttemptTimeout}`,
  `Deps`, constantes `Default*`, `BudgetScopeRun/Stage`, `ValidateStage`.
- Errores centinela: `ErrInvalidConfig`, `ErrUnknownProvider`, `ErrMissingAPIKey`, `ErrInvalidRequest`,
  `ErrInvalidSchema`, `ErrInvalidOutput`, `ErrBudgetExceeded`, `ErrRetriesExhausted`, `ErrTimeout`,
  `ErrUnauthorized`, `ErrModelNotFound`, `ErrRateLimited`, `ErrEmptyResponse`. Tipados: `*StatusError`
  (proveedor, código HTTP), `*RetryError` (proveedor, intentos, causa), `*BudgetError` (etapa, alcance,
  límite, usado), `*OutputError` (etapa, intentos, causa).

`llmtest`:
- `NewProvider(name, clock) *Provider`: proveedor simulado; `Record(prompt, ...Reply)`, `RecordHash`, `On(system,
  user, ...)`, `Calls()`. Respuestas en orden; la última se repite. Prompt desconocido → `ErrUnknownPrompt`.
- `Prompt(system, ...Message)` (clave canónica), `Hash(prompt)` (SHA-256).
- `Reply` y constructores `Text`, `InvalidJSON`, `Status`, `Fail`, `.WithUsage`, `.WithDelay`.
- `NewClock(start) *Clock` (`Now`, `After`, `Advance`, `BlockUntil`), `Sleeper` (`Waits`), `FixedRand`,
  `Recorder` (`Records`, `Err`).

## Integraciones

- `telemetry`: usa `telemetry.UsageRecord` (sin modificarlo). `CostUSD` queda en 0; lo calcula telemetry.
- `config`/`cli` (pendiente de esos módulos): mapear `Config` desde `config.yml`, `ErrBudgetExceeded` →
  código 3, `ErrUnauthorized`/`ErrModelNotFound`/`ErrMissingAPIKey` → validación previa.

## Decisiones dentro del margen

- Adaptadores en el mismo paquete `llm` (no subpaquetes) para que `New` elija proveedor por configuración
  sin ciclo de importación (CA-LLM-01.1).
- Salida estructurada por instrucción en el prompt de sistema con el esquema (igual en ambos adaptadores y
  en servidores locales) más validación propia con `jsonschema/v6`; se quita una cerca ```json si existe.
- Reintento por salida inválida reenvía la misma petición; `MaxOutputAttempts` y `MaxAttempts` cuentan
  intentos totales. Defaults: 3 salidas, 4 intentos, espera 1 s ×2 hasta 30 s, +0–50 % de variación
  (esperas estrictamente crecientes hasta el tope), timeout por intento 2 min medido en el reloj inyectado.
- Reintentables: 408, 429, 5xx, timeouts. El resto falla al instante con el nombre del proveedor.
- Presupuesto: la llamada que cruza el límite se permite (su tamaño solo se conoce en la respuesta); la
  siguiente se corta. Cuenta también las respuestas inválidas. `Validate` registra consumo pero no consume
  presupuesto.
- SDK sin reintentos propios (`WithMaxRetries(0)`). Anthropic con `WithoutEnvironmentDefaults` (no lee
  `ANTHROPIC_*`); OpenAI: base URL y key explícitas sobreescriben `OPENAI_BASE_URL`/`OPENAI_API_KEY`.
- `APIKeyEnv` vacío = sin key (servidores locales). Si está definido y falta, error que nombra la variable.
- Fallo del `UsageRecorder` se registra en log y no hace fallar la llamada ya pagada.
- OpenAI usa `max_completion_tokens`.

## Problemas

- T-LLM-03.1 pide "código 3": el código de salida es de la CLI; aquí se verifica corte, etapa y
  `ErrBudgetExceeded`. Falta su verificación en la CLI.
- El SDK de OpenAI no permite desactivar las variables `OPENAI_ORG_ID`/`OPENAI_PROJECT_ID` del entorno sin API
  interna; no son secretos, se aceptan.
- `go.mod` marca los SDK como `// indirect`; no se tocó (`go mod tidy` es del coordinador).
