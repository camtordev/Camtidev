# Módulo `seed` (mínimo del MVP)

Prepara los datos del sandbox después de `execution`: seeders del proyecto o comandos de
`config.yml` (HU-DAT-02) y un usuario de prueba por rol con el mecanismo del framework (HU-DAT-04).
Datos sintéticos (HU-DAT-03) y plantilla clonable (HU-DAT-05) quedan fuera del MVP reducido.

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-DAT-02.1 | I | no ejecutable en la sesión (BL-001) | `TestDAT02_1_ProjectSeedersRun` |
| T-DAT-02.2 | I | no ejecutable en la sesión (BL-001) | `TestDAT02_2_ConfiguredCommandReplacesDetected` |
| T-DAT-02.3 | I | no ejecutable en la sesión (BL-001) | `TestDAT02_3_BrokenSeederOffersToContinue` |
| T-DAT-04.1 | I | no ejecutable en la sesión (BL-001) | `TestDAT04_1_OneUserPerRole` |
| T-DAT-04.2 | A | diferida (D-04) | login por la interfaz real: requiere la exploración con navegador (HU-EXP) |
| T-DAT-04.3 | I | no ejecutable en la sesión (BL-001) | `TestDAT04_3_DeclaredCredentialsAreUsed` |

- Las pruebas I construyen F-LAR (composer, BL-001); están escritas según la especificación y corren
  en CI.
- Extra U con un sistema simulado: `TestDAT02_DetectedLaravelSeeders`,
  `TestDAT02_ConfigCommandsReplaceDetected`, `TestDAT02_FailingSeederOffersToContinue`,
  `TestDAT04_UsersPerRole`, `TestUsersWithoutAdapterAreReported`.
- Extra I: `cli` `TestGenerateStartsSeedsAndStops` (la etapa `seed` corre en `generate` sobre F-INC y
  escribe `report.json` y `users.json`).

## Paquetes y archivos

- `internal/seed/`: `doc.go`, `seed.go` (interfaces, tipos, `New`), `adapter.go` (adaptador Laravel),
  `prepare.go` (`Preparer`), `stage.go` (etapa del pipeline) y pruebas U e I.

## API exportada

- `Seeder` (`Prepare(ctx, Input) (*Report, error)`), `Preparer`, `New(Deps{Random, Logger})`.
- `System` (interfaz que implementa `*execution.System`: `Exec`, `WebComponent`, `WebFramework`).
- `Input{System, SrcDir, Commands, Roles, Answers, Asker}`, `Role`, `User`, `Report{Commands, Source,
  Continued, Questions, Users, Warnings}`, `CommandRun`, `UserRecord`.
- `NewStage(seeder, StageOptions{Commands, Roles, Asker})`: etapa `seed`, entradas `ingest/src`,
  `execution/system.json` y `execution/recipe.yml`; salidas `report.json` y `users.json`.
- `ContinueID` (`seed.continue`), `AnswerContinue`, `AnswerStop`; errores `ErrSeedFailed`,
  `ErrUserFailed`.

## Integraciones

- `execution`: `LoadSystem` y `System.Exec` (`docker compose exec`, los valores viajan como variables,
  nunca en la línea de comandos); las respuestas guardadas en la receta (`answers`) incluyen
  `seed.continue`.
- `cli`: `GeneratorDeps.Seeder`; `config.yml` aporta `seed.commands` y `roles`.

## Decisiones dentro del margen

- **Comandos detectados (Laravel):** `php artisan migrate --force` y, si existe `DatabaseSeeder.php`,
  `php artisan db:seed --force`. Con `seed.commands` en `config.yml` se usan esos y no los detectados
  (CA-DAT-02.2). Sin framework conocido no se ejecuta nada.
- **Seeder que falla:** se reporta el comando y su error, y se ofrece continuar con la pregunta
  `seed.continue` (`continue`/`stop`). Sin datos sintéticos en el MVP, continuar conserva lo que haya
  creado el seeder y deja un aviso. En modo no interactivo la pregunta sale con código 2.
- **Usuarios:** solo los declarados en `config.yml` (la detección de roles es posterior). Laravel:
  `php artisan tinker --execute` con Eloquent y `Hash::make`, rol en la columna `role` si existe. Una
  contraseña vacía se genera con `crypto/rand` y queda en `seed/users.json` del espacio de trabajo,
  nunca en el repositorio. Sin adaptador (por ejemplo Spring), el usuario queda en el reporte con un
  aviso para crearlo a mano.

## Problemas encontrados

- Ninguno propio del módulo; las pruebas I dependen de construir F-LAR (BL-001).
