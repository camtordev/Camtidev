# Módulo `model`

Contrato central (RP-07): entidades con IDs por clave natural, hechos con evidencia, origen y
confianza, reconciliación por rango de fuente con discrepancias, JSON canónico por colección más
`manifest.json`, validación con JSON Schema y consultas para el agente. Historias HU-MOD-01 a
HU-MOD-05.

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-MOD-01.1 | U | pasa | `TestMOD01_1_InvalidFactReportsFieldPath`, `TestMOD01_1_MissingPropertyPath` |
| T-MOD-01.2 | U | pasa | `TestMOD01_2_FLARDeclaresSchemaVersion` |
| T-MOD-01.3 | U | pasa | `TestMOD01_3_FutureMajorRejected`, `TestMOD01_3_VersionCompatibility` |
| T-MOD-02.1 | U | pasa | `TestMOD02_1_FactWithoutEvidenceRejected`, `TestMOD02_1_StoredFactWithoutEvidenceRejected` |
| T-MOD-02.2 | I | pasa | `TestMOD02_2_FLAREvidenceResolves` (+ negativos U `TestMOD02_2_*`) |
| T-MOD-02.3 | U | pasa | `TestMOD02_3_ConfidenceRisesWithObservation`, `TestMOD02_3_ConfidenceTable` |
| T-MOD-03.1 | U | pasa | `TestMOD03_1_HigherRankPrevails` |
| T-MOD-03.2 | U | pasa | `TestMOD03_2_DiscrepancyListed` |
| T-MOD-04.1 | U | pasa | `TestMOD04_1_ShortestPathFLAR`, `TestMOD04_1_NoPathForRole` |
| T-MOD-04.2 | U | pasa | `TestMOD04_2_FieldDetailEmail`, `TestMOD04_2_FieldDetailCitesCurrentFactsOnly` |
| T-MOD-04.3 | U | pasa | `TestMOD04_3_HiddenScreensAvoided` |
| T-MOD-04.4 | U | pasa | `TestMOD04_4_QueriesAreDeterministic` |
| T-MOD-05.1 | U | pasa | `TestMOD05_1_SerializationIsByteIdentical`, `TestMOD05_1_BuildIsDeterministic` |
| T-MOD-05.2 | I | diferida (D-04) | Requiere regenerar F-LAR (H6). Extra U: `TestMOD05_2_UnchangedNaturalKeysKeepIDs` |
| T-MOD-05.3 | U | pasa | `TestMOD05_3_DiffAddedAndRemoved` |

- Extra U: `TestMOD03_ReconciliationIsOrderIndependent`, `TestMOD03_AppliesPredicates`,
  `TestMOD04_SearchStatusAndLocators`, `TestSchemasMatchPublished`, `TestStoreDetectsCorruption`.
- Mutaciones verificadas: sin filtro de visibilidad en la ruta falla T-MOD-04.3; con el rango
  invertido fallan T-MOD-03.1 y T-MOD-03.2.
- `go test ./...`, `go test -tags integration ./...` (también `-race` en `model`), `go vet`,
  `gofmt` y `golangci-lint` (con y sin `--build-tags integration`) en verde; archtest sin hallazgos.
- JSON: `pruebas/HU-MOD-01.json` a `pruebas/HU-MOD-05.json`.

## Paquetes y archivos

- `internal/model/`: `doc.go`, `model.go` (interfaces, errores, `SchemaVersion`), `entities.go`,
  `enums.go`, `ids.go`, `keys.go` (claves naturales), `integrity.go`, `schema.go` (esquemas
  embebidos y errores con ruta), `canonical.go` (`Encode`, `Decode`, versión), `build.go`,
  `reconcile.go`, `apply.go`, `store.go`, `evidence.go`, `diff.go`, `query.go`, `path.go`,
  `search.go`, `field.go`; copias embebidas `*.schema.json`; pruebas `*_test.go` e
  `integration_test.go`.
- `internal/model/modeltest/`: carga del modelo de F-LAR y búsquedas por nombre.
- `schemas/model/`: `model.schema.json` (documento completo; cada archivo de colección se valida con
  `#/properties/<colección>`), `manifest.schema.json`, `evidence-index.schema.json` (draft 2020-12).
- `testdata/fixtures/f-lar/`: `model.json` hecho a mano, `README.md` con estados, transiciones y la
  ruta verificada a mano, `model-resources/` (código mínimo, capturas, red, introspección,
  `evidence-index.json`).

## API exportada

- `Builder.Build(ctx, Input)`, `NewBuilder()`: asigna IDs vacíos, convierte `Claim` en hechos y
  evidencias, reconcilia, crea discrepancias, aplica valores y valida esquema e integridad.
- `Input{AnalysisKey, Entities, Claims}`, `Claim{Subject, Predicate, Value, Origin, Evidence}`.
  Predicados aplicados: campo `type`, `required`, `options`, `rule:<tipo>`, `message:<tipo>:<idioma>`;
  pantalla `title`, `roles`, `tech_status`; acción `destructive`, `tech_status`; integración
  `simulated`, `available`.
- `Store.Save/Load(ctx, dir)`, `NewStore()`: un archivo por colección + `manifest.json` (versión,
  clave, conteos, hash); Load verifica versión, hash, esquema, conteo e integridad.
- `Query` (`NewQuery(m)`): `SearchFeatures(text, role, lang)`, `ShortestPath(from, to, role)`,
  `FieldDetail(field)`, `ScreenStatus(screen)`, `ElementLocators(element)`; tipos `Feature`,
  `Path`, `Step`, `FieldDetail`, `Attribute`, `RuleDetail`, `Message`, `ScreenStatus`.
- `Encode(m)`, `Decode(data)`: documento completo canónico y validado. `CheckVersion(v)`,
  `CheckIntegrity(m)`, `Compare(prev, next)` (`Change`, `ChangeKind`), `ConfidenceOf(origins)`,
  `VerifyEvidence(ctx, m, Resources)`, `WriteEvidenceIndex`/`ReadEvidenceIndex` (`EvidenceIndex`),
  `Schemas()`.
- IDs: `ComponentID`, `RoleID`, `ScreenID`, `StateID`, `ElementID`, `FieldID`, `RuleID`,
  `ActionID`, `TransitionID`, `FlowID`, `IntegrationID`, `EvidenceID`, `FactID`, `DiscrepancyID` y
  constantes `Prefix*`.
- Entidades y enumeraciones: `Model`, `Component`, `Role`, `Screen`, `State`, `Element`, `Locator`,
  `Box`, `Field`, `Rule`, `Action`, `Transition`, `Flow`, `Integration`, `Evidence`, `Fact`,
  `Discrepancy`; `Origin` (con `Rank`), `Confidence`, `FactStatus`, `EvidenceKind`, `Visibility`,
  `TechStatus`, `StateKind`, `ActionKind`, `TransitionResult`, `RuleKind`, `IntegrationKind`.
- Errores: `ErrInvalid` (`*ValidationError` con `Issue{Path, Message}`), `ErrIncompatibleVersion`,
  `ErrNoEvidence`, `ErrIntegrity`, `ErrCollision`, `ErrCorrupt`, `ErrUnresolvedEvidence`,
  `ErrNotFound`, `ErrNoPath`.

## Integraciones

- No importa ningún otro módulo de dominio (archtest en verde); solo stdlib, `jsonschema/v6` y
  `testify` en pruebas. Lo consumirán explore/analysis (vía `Input`), review, pack, replica, agent
  y regen; no hay integración real todavía.

## Decisiones (dentro del margen de la especificación)

- Clave natural: partes unidas con `\x1f`; listas dentro de la clave unidas con `,`; método HTTP en
  mayúsculas (Build lo normaliza).
- Rutas de errores como JSON Pointer desde la raíz del documento (`/facts/0/origin`), también para
  archivos de colección.
- Esquema sin `additionalProperties: false` para que una versión menor más nueva (solo campos
  opcionales) siga siendo legible; se rechaza toda versión mayor distinta, mayor o menor.
- Desempate de reconciliación: rango, luego número de fuentes distintas, luego valor menor.
  Confianza por valor (orígenes que afirman el mismo sujeto, predicado y valor).
- Evidencia `hash` = `sha256:` del archivo referido (código, red, introspección); las capturas sin
  hash, en `evidence-index.json`. `excerpt` opcional para que el modelo publicado lo quite.
- `State.name` opcional (etiqueta legible) para nombrar estados como "inicio".
- Rutas: solo transiciones con resultado `success` del rol, hacia pantallas no ocultas y abiertas
  al rol (sin roles = pública). `warning` e `in_development` siguen siendo navegables; solo
  `hidden` se excluye.
- `FieldDetail` cita solo hechos vigentes; los perdedores quedan en el modelo pero no se citan.
- Pantalla oculta: `ScreenStatus` devuelve solo ID y visibilidad; campo, elemento y estados de ella
  dan `ErrNotFound`.
- El modelo publicado (pantallas ocultas y `excerpt` fuera) lo produce `review` (`Applier.Apply`);
  `model` no lo implementa.

## Problemas

- Ninguno bloqueante. T-MOD-05.2 diferida por D-04 hasta H6.
