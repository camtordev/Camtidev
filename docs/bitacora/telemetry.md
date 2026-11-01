# Módulo `telemetry`

Logs estructurados sin secretos (HU-ORQ-04) y consumo del LLM (HU-OBS-01 a HU-OBS-03).

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-ORQ-04.1 | U | pasa | `TestORQ04_StructuredLogLines/T-ORQ-04.1…` |
| T-ORQ-04.2 | U | pasa | `TestORQ04_SecretsMasked/T-ORQ-04.2…`, `TestORQ04_MaskPatterns/T-ORQ-04.2…` |
| T-OBS-01.1 | I | diferida (D-04, generación F-LAR H2-H7) | extra U: `TestOBS01_ExtraOneRecordPerCall` |
| T-OBS-01.2 | A | diferida (D-04, réplica y agente H8) | extra U: `TestOBS01_ExtraRecordsSeparatedBySession` |
| T-OBS-01.3 | U | pasa | `TestOBS01_PricingCost/T-OBS-01.3…` (igualdad exacta) |
| T-OBS-02.1 | U | pasa | `TestOBS02_Aggregate/T-OBS-02.1…` |
| T-OBS-02.2 | U | pasa | `TestOBS02_CostJSONSchema/T-OBS-02.2…` |
| T-OBS-03.1 | U | pasa | `TestOBS03_ConsumptionAlert/T-OBS-03.1…` |

- HU-ORQ-04 completa. HU-OBS-02 y HU-OBS-03 completas en su lógica; el comando `cost --json` y la
  salida de `status` los cablea el módulo `cli`. HU-OBS-01 con dos pruebas diferidas.
- Suite del módulo: 50 subpruebas U en verde, también con `-race`. `gofmt`, `go vet` y
  `golangci-lint run ./internal/telemetry/...` sin incidencias.
- Se verificó que las pruebas de la especificación fallan al romper la lógica (enmascarado,
  agregación, división por millón y comparación del umbral).
- Resultados en JSON: `pruebas/HU-ORQ-04.json`, `pruebas/HU-OBS-01.json`, `pruebas/HU-OBS-02.json`,
  `pruebas/HU-OBS-03.json`.

## Paquetes y archivos

- `internal/telemetry/`: `doc.go`, `telemetry.go` (interfaces, errores, `New`), `usage.go` (tipos
  compartidos, sin cambios), `recorder.go`, `pricing.go`, `aggregate.go`, `filestore.go`, `mask.go`,
  `logger.go`, `alert.go` y sus `_test.go`.
- `internal/telemetry/telemetrytest/`: `Clock` controlable y `MemoryStore`.
- `schemas/cost.schema.json`: esquema draft 2020-12 del informe de costo.

## API exportada

- `UsageRecorder` (`Record`): registra una llamada al LLM.
- `UsageStore` (`Append`, `Load`): persistencia de registros; hoy `FileStore`, en H8 un almacén SQLite.
- `Clock` / `SystemClock`: hora inyectable.
- `New(Options) (*Recorder, error)`: `Recorder.Record` pone la hora del reloj si falta (en UTC),
  calcula el costo con `Pricing` si viene en 0 (avisa en el log si el modelo no tiene precio) y guarda.
- `Price`, `Pricing.Cost(model, in, out) (float64, bool)`: costo en USD por millón de tokens.
- `Aggregate([]UsageRecord) CostReport`: función pura; totales, por etapa, por sesión y por día UTC.
  `Totals.Add`, `DayKey(t)`, `CostReportFormatVersion`.
- `NewFileStore(path) *FileStore`, `Path`, `Append`, `Load`; `UsageFileName = "usage.jsonl"`.
- `NewMasker() *Masker`, `Mask(s)`, `IsSecretKey(key)`; `Redacted = "[REDACTED]"`.
- `NewLogger(w, LoggerOptions) *slog.Logger`, `WithStage(logger, stage)`; `StageKey`, `DefaultStage`.
- `CheckDailyLimit(day, limit, used, threshold) (Alert, bool)`, `Alert.String()`,
  `NewAlerter(AlertOptions) (*Alerter, error)`, `Alerter.Check(ctx, used)`, `Alerter.Warnings()`;
  `DefaultAlertThreshold = 0.8`.
- Errores centinela: `ErrNoStore`, `ErrStore`, `ErrMalformedRecord`, `ErrInvalidThreshold`.

## Integraciones

- `llm`: debe llamar `UsageRecorder.Record` por cada llamada con etapa o sesión, modelo y tokens.
- `cli`: `cost` carga `FileStore` en el espacio de trabajo y emite `Aggregate`; `--json` valida con
  `schemas/cost.schema.json`. `status` añade `Alerter.Warnings()` a `pipeline.RunStatus.Warnings`.
- Todos los módulos: logger de `NewLogger` inyectado, con `WithStage` por etapa.
- Sin pruebas de integración propias todavía: llegan con T-OBS-01.1 y T-OBS-01.2.

## Decisiones

- Claves del log: las estándar de `slog` (`time`, `level`, `msg`) más `stage`; si el evento no tiene
  etapa se escribe `DefaultStage` ("cli"). Con `WithGroup` la etapa queda en el nivel superior.
- Se enmascaran mensaje y atributos (texto, errores, `Stringer`, `[]byte` y estructuras cuyo texto
  contiene un secreto), y por completo el valor de un atributo cuya clave nombra un secreto.
  Patrones: `sk-…`, bearer, claves AWS, tokens de GitHub y Slack, JWT, bloques de clave privada,
  credenciales en URL y `clave=valor` / `clave: valor` con password, secret, token, api_key, etc.
  "token" solo cuenta si termina la clave o va seguido de separador: `inputTokens` no es secreto.
- Costo: una sola división final por 1e6 para un resultado correctamente redondeado.
- `FileStore`: permisos 0600; una línea que no decodifica (escritura interrumpida) se salta, se
  devuelven los registros válidos junto con `ErrMalformedRecord`; antes de añadir se cierra una cola
  sin salto de línea para no pegar el registro nuevo a ella.
- Alerta: unidad genérica (la del límite diario); 0 desactiva; se registra una advertencia solo la
  primera vez de cada día UTC; el umbral debe estar en (0, 1].
- El almacén SQLite del servidor de réplica (H8) queda para cuando `modernc.org/sqlite` entre en
  `go.mod`; implementará `UsageStore`.

## Problemas

- Ninguno bloqueante.
