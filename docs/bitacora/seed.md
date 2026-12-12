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

# HU-DAT-01 · Esquema real y aislamiento de datos

Pruebas U que pasan: T-DAT-01.1 (esquema leído tras migrar), T-DAT-01.2 (migración rota, con su nombre), T-DAT-01.3
(base externa ignorada). Las pruebas I sobre F-LAR están escritas en `integration_schema_test.go` y se corren en una máquina
con red normal (BL-001). Detalle en `pruebas/HU-DAT-01.json`.

## Cambios

- `seed/migrate.go`: la migración sale de la lista de comandos del adaptador (`adapter.migrate`, Laravel
  `php artisan migrate --force`; Spring no ejecuta nada porque migra al arrancar). Si falla, `*MigrationError` (con
  `errors.Is(err, ErrMigrationFailed)`) trae la migración que corría, sacada de la salida (`laravelMigration`), y la etapa se
  detiene sin ofrecer continuar. Los comandos de `config.yml` siguen reemplazando lo detectado, migración incluida
  (CA-DAT-02.2).
- `seed/schema.go`: `Input.Database` (servicio y motor) permite leer `information_schema` desde el contenedor de la base
  (`mysql` o `psql`) y guardar tablas y columnas (nombre, tipo, nulabilidad, clave primaria) en `Report.Schema` y en la salida
  nueva `seed/schema.json`. Si no se puede leer, es una advertencia, no un corte. La etapa saca `Database` de la receta.
- `execution/sandbox/env.go`: la conexión a la base del sandbox (`DB_*`, `DATABASE_URL`, `SPRING_DATASOURCE_*`) se aplica
  después de `config.yml` y de las variables de la receta, así que nada del proyecto puede apuntar a otra base.

## Decisiones

- El esquema se lee con SQL en el contenedor de la base y no con el framework, para que sirva para cualquier stack.
- El plan pedía `config.yml` para sobrescribir el comando de migración; se cubre con `seed.commands`, que ya reemplaza todo
  lo detectado. No se agregó un campo nuevo.
- Con un proyecto que usa la base del propio compose del dev (método compose) el entorno no se genera aquí; queda fuera.

## Pendiente

- Cablear `Input.Database` también cuando HU-DAT-03 y 05 consuman `schema.json`.

## HU-DAT-03 — Datos sintéticos coherentes

Estado: hecha con pruebas U; la I contra PostgreSQL real está escrita y falta correrla (Docker).

### Paquete `internal/seed/synth`
- `schema.go`, `queries.go`, `parse.go`: introspección de columnas, llaves foráneas, únicos y checks de PostgreSQL y MySQL
  con el cliente del contenedor (`Runner.Query(sql)`); de los checks se entienden las listas de valores (`IN`, `= ANY`)
  y las cotas inferiores (`>=`, `>`); cualquier otro check lo rechaza la base y el error se reporta.
- `order.go`: orden de padres a hijos (Kahn con orden alfabético, determinista). Un ciclo se rompe con una FK que acepta
  NULL (se inserta NULL y se completa con `UPDATE` al final); si ninguna acepta NULL, `ErrCycle`. Una autorreferencia no es ciclo.
- `generators.go`, `words.go`: gofakeit con semilla (`gofakeit.New(seed)`), reglas por nombre (`email`, `name`/`nombre`,
  `phone`/`telefono`, `amount`/`monto`/`price`, …) y por tipo; listas propias en español porque gofakeit no las tiene.
  Fechas desde una época fija, así la misma semilla da lo mismo cualquier día. Sin NULL salvo ciclos.
- `rows.go`: cada fila se valida contra únicos (clave primaria incluida) y se redibuja hasta 30 veces; desde el intento 10
  los valores se vuelven distintos a propósito. Ids explícitos 1..N y, en PostgreSQL, `setval` de la secuencia.
  FKs: se elige una fila padre al azar; si el padre ya tenía datos, se leen sus claves.
- `mapping.go`: `Mapper` y `LLMMapper` (una sola llamada `Tier: Fast` por esquema con las columnas que ninguna regla reconoce;
  solo se aceptan nombres del conjunto cerrado `Generators`; un fallo es un aviso, no un error). Se guarda en
  `seed/column-mapping.json` y la receta tiene `column_mapping` (esquema en sus dos copias) para no volver a preguntar.
- `seed.Input.Synthetic` / `StageOptions.Synthetic` activan la generación después de los seeders del proyecto; solo se llenan
  las tablas vacías. `Report.Synthetic` lista tablas y filas.

### Pruebas
| ID | Resultado |
|---|---|
| T-DAT-03.1 (I) | U `TestDAT03_1_NoConstraintIsViolated…` pasa (única, check, FKs a filas existentes); I `TestDAT03_RealPostgresAcceptsTheGeneratedData` escrita |
| T-DAT-03.2 (U) | pasa: correos válidos, nombres no vacíos, montos ≥ 0 |
| T-DAT-03.3 (U) | pasa: misma semilla, mismas sentencias; otra semilla, otras |
| T-DAT-03.4 (U) | pasa: `en` sin palabras del español; `es` con nombres de la lista |
| T-DAT-03.5 (I) | U pasa (25 filas por tabla, 3 en una tabla sobrescrita); I con PostgreSQL real escrita |

### Pendiente
- `bunji generate` aún no pasa `Synthetic` ni lee `seed.rows_per_table` de `config.yml` (HU-CLI-01).
- Fixture F-NOS como proyecto: la prueba usa su esquema en SQL. Se promueve `column-mapping.json` a la receta con `bunji review`.
