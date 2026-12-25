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

### SQLite (apps sin servicio de base)
Medido en django-beginners-guide, sayhello, bluelog, albumy y flasky: la base es un archivo SQLite dentro del contenedor
de la app, sin servicio `database` en la receta, y las tablas quedaban vacías (sin páginas de detalle en la exploración).
- `synth.EngineSQLite` (`synth/sqlite.go`): introspección con `sqlite_master` y las funciones `pragma_table_info`,
  `pragma_foreign_key_list`, `pragma_index_list`/`pragma_index_info` (SQLite ≥ 3.16), con las mismas columnas que los otros
  motores. Un `INTEGER PRIMARY KEY` único es el rowid (auto); la longitud sale de `varchar(n)`. SQLite no lista los checks:
  se sacan del `CREATE TABLE` con un escáner de paréntesis que ignora el texto entre comillas. Booleanos como 1/0.
- `parse.go`: una FK con solo la tabla (`REFERENCES padre`) apunta a su clave primaria; una FK a `<tabla>__old` que no
  existe apunta a `<tabla>` (Django < 2.1.5 sobre SQLite ≥ 3.26 deja así las FKs; medido en django-beginners-guide, donde
  `boards_post.topic_id` apunta a `boards_topic__old`).
- Tablas de framework (todos los motores, `synth.go`): nunca se llenan las de historial de migraciones, sesiones, caché y
  colas (`django_migrations`, `django_session`, `alembic_version`, `schema_migrations`, `flyway_schema_history`, …); las de
  nombre ambiguo (`jobs`, `sessions`, `cache`, `migrations`) solo si tienen la columna de Laravel. `TableReport.Reason`
  dice por qué se saltó una tabla (`has rows` o `framework table`).
- `seed/sqlitefile.go`: sin `Input.Database`, se busca el archivo en el componente web. Primero la configuración
  (`DATABASE_URL`, `SQLALCHEMY_DATABASE_URI`, `DATABASE_URI` con `sqlite:///relativa` o `sqlite:////absoluta`, o
  `DB_CONNECTION=sqlite` + `DB_DATABASE`); una ruta relativa se resuelve contra el directorio de trabajo y contra
  `instance/` (Flask-SQLAlchemy 3). Si no existe, se buscan `*.sqlite3`, `*.sqlite` y `*.db` bajo el directorio de trabajo
  (profundidad 4, sin `node_modules`, `.venv`, `site-packages`, `vendor`, `.git`). Solo cuenta un archivo que abre como
  SQLite y tiene tablas; con cero o con varios no se adivina: se omite con un aviso en el reporte. El archivo elegido, el
  cliente y el porqué quedan en el log y en `Report.SQLite`.
- `seed/sqlite.go`: el SQL se ejecuta en el contenedor con `sqlite3` si está, si no con `python3 -c` y el módulo
  `sqlite3` de la biblioteca estándar; archivo y sentencia viajan en variables (`BUNJI_SQLITE_FILE`, `BUNJI_SQL`), nunca
  en la línea de comandos. Sin cliente, se omite con aviso. Las FKs no se activan en la conexión (como SQLite por defecto
  y como la abren la mayoría de las apps): una FK a una tabla inexistente rechazaría cada fila; el generador ya toma cada
  clave de una fila padre existente y las pruebas lo verifican con `PRAGMA foreign_key_check`.

Pruebas: U `TestDAT03_1_SQLiteSchemaComesFromTheCatalog`, `TestDAT03_1_SQLiteAcceptsTheGeneratedRows`,
`TestDAT03_3_SQLiteSameSeedSameRows`, `TestFrameworkTablesNeedTheirMarkerColumn`,
`TestForeignKeysOnRenamedDjangoTablesPointToTheTable` (SQLite real en proceso con `modernc.org/sqlite`, ya en el stack);
U del seed con un contenedor simulado cuyos archivos son bases reales (configuración, carpeta `instance/`, búsqueda,
ambigüedad, sin cliente, sin archivo) y U de lectura de URLs. I `TestDAT03_RealSQLiteInTheAppContainerGetsValidRows`
(python:3.12-alpine, sin `sqlite3`): pasa. Verificado a mano: el cliente `sqlite3` de punta a punta en el host, y la imagen
de django-beginners-guide tras `migrate` (Django 1.11): 10 filas por tabla, `/boards/1/` responde 200 con el tablero
generado.

### Pendiente
- `bunji generate` aún no pasa `Synthetic` ni lee `seed.rows_per_table` de `config.yml` (HU-CLI-01).
- SQLite: `schema.json` sigue vacío sin servicio de base (la introspección del seed es solo PostgreSQL y MySQL); FKs de
  varias columnas se ignoran; un archivo creado en un volumen fuera del directorio de trabajo solo se halla por configuración.
- Fixture F-NOS como proyecto: la prueba usa su esquema en SQL. Se promueve `column-mapping.json` a la receta con `bunji review`.

## Reanudación y tablas de Rails (2026-12-23)

- **Reanudar con datos (HU-ORQ-03):** al reanudar, la ejecución levanta el sistema con la base vacía y la etapa `seed`,
  reutilizada, no volvía a sembrar: la exploración corría sin registros ni usuarios de prueba, y `--keep-running` dejaba
  servido un sistema sin usuarios. `seed.Stage` implementa ahora `Reviver`: repite la siembra con las mismas
  credenciales y el mismo mapeo, sin tocar sus artefactos. Prueba U `TestSeedStage_ReviveFillsTheEmptyDatabase`.
- **Tablas de Rails (HU-DAT-03):** `active_storage_*`, `action_text_*` y `action_mailbox_*` quedan vacías; un adjunto
  falso apunta a un archivo que no existe y rompe la página. Prueba U `TestDAT03_1_RailsEngineTablesStayEmpty`.
- **Login (HU-EXP-01):** aterrizar en una página con error 5xx, fuera del login, ya no cuenta como login rechazado.
- **Fechas en SQLite (HU-DAT-03):** el número de `datetime(6)` es una precisión, no un largo; las fechas salían cortadas
  («2025-0») y las páginas de Rails con fecha daban HTTP 500. Prueba U `TestDAT03_2_SQLitePrecisionIsNotALength`.

## CHECK con números (HU-DAT-03, 2026-12-23)

Los valores de `CHECK (x IN (0, 1))` se leen aunque no lleven comillas. SQLAlchemy lo pone en cada `Boolean`, y las
corridas de `bluelog` y `albumy` fallaban en `seed`.

En `seed`, una columna `site`, `link` u `homepage` recibe una dirección web; con una palabra suelta salían enlaces falsos.

**Servicio de base de datos sin usar (HU-DAT-03):** si el servicio declarado no tiene tablas, los datos se generan en el
archivo SQLite de la aplicación. Flasky declara MySQL solo para producción y se exploraba sin datos.

**Filas que no caben (HU-DAT-03):** si las restricciones dejan menos filas de las pedidas (una tabla de seguidores con un
solo usuario), se insertan las que caben y queda un aviso; antes la corrida entera fallaba (microblog).

**UUID en texto fijo (HU-DAT-03):** `char(32)` y `char(36)` reciben un UUID. Con otro texto, Django respondía 500 en cada
página con ese registro (`django-locallibrary`).

**Migraciones de Prisma (HU-DAT-01):** si la base del sandbox está vacía y el proyecto trae `migrations/*/migration.sql`
junto a `schema.prisma`, se ejecuta `prisma migrate deploy`. `DATABASE_URL` se toma del propio esquema aunque no haya
`.env.example`.

**Migraciones (HU-DAT-01):** Django, Rails y Flask-Migrate aplican las suyas antes de los comandos de `config.yml`; si fallan, queda un
aviso. **Script de datos (HU-DAT-02):** en Node se ejecuta `db:seed`, `seed` y nombres parecidos de `package.json`.

**Usuario de prueba (HU-DAT-04):** Django lo crea con su propio modelo de usuario. En Laravel, un login que no es un correo va a la
columna `username`. Si los comandos del dev ya preparan los datos, no poder crearlo es un aviso. Los errores de Laravel muestran el
mensaje de la excepción y no la última línea de la traza.

## Colecciones de Mongoose (HU-DAT-03, 2026-12-24)

Una aplicación de Node con Mongoose empezaba con las colecciones vacías. Ahora, tras los comandos de `config.yml` o el script de
datos de `package.json` y antes de los usuarios, las colecciones vacías reciben documentos.

- **`seed/mongoose.go`**: se activa si un `package.json` (hasta 3 carpetas de profundidad) depende de `mongoose`. Cualquier fallo
  (sin Node, sin Mongoose, modelos que no cargan, tiempo agotado) es un aviso en el informe, nunca una etapa fallida.
- **`seed/documents`**: `Run(ctx, Config)` devuelve un `synth.Report` con las colecciones. Ejecuta `models.cjs` con `node -e` en el
  contenedor de la aplicación, primero para describir los esquemas y luego para agregar lo que genera Go.
- **`synth.Values`** (`NewValues`, `Draw`, `IntN`, `Hex`, `Matching`) y `synth.Recognize`: los generadores de las tablas, para
  valores sueltos.
- **Seguridad de los datos**: el proceso que carga código de la aplicación no abre conexiones ni servidores. La base la toca solo
  un proceso hijo (`client.cjs`) sin código de la aplicación, con la dirección `BUNJI_MONGO_URI` del sandbox. Solo cuenta, lee
  `_id` e inserta, y solo si la colección tiene los documentos esperados.
- **Reglas**: tipos, `required`, `enum`, `min`/`max`, largos, `match`, índices únicos (también compuestos), referencias, listas,
  subdocumentos y discriminadores. Los identificadores se asignan antes, así que los ciclos no necesitan una segunda pasada. Las
  imágenes son PNG incrustados, porque el sandbox no tiene internet. Se omiten las colecciones con vencimiento (TTL).
- **Validadores propios**: si rechazan un valor opcional, se quita; si es obligatorio, el documento se inserta igual y queda un aviso.

Pruebas: U en `seed/documents` y `seed/mongoose_test.go`. I `TestDAT03_RealMongoGetsTheDocumentsOfTheModels` con MongoDB 5.0 y
Mongoose 5, 6, 7, 8 y 9 (instala Mongoose con `npm`): pasa. A mano: `bestbags-nodejs-ecommerce` (la portada pasa de 500 a 200),
`Mybrary` y `node-express-mongoose-demo`; Node 14 y 18, módulos ES y TypeScript con `tsx`.

Límites: los esquemas de NestJS sin `model()` no se detectan; los `pre('save')` no se ejecutan; los totales no cuadran con sus
líneas; dos modelos que se listan mutuamente no coinciden; no se usa `column_mapping` ni el LLM; no se crean usuarios de prueba.

## Base de datos desde un archivo `.sql` (HU-DAT-01, 2026-12-24)

Muchos proyectos (Spring con MyBatis, PHP sin framework, Express con mysql) no tienen migraciones: su README pide importar un
`.sql`. Antes la base del sandbox quedaba vacía y las páginas fallaban. Ahora, si tras las migraciones no hay ninguna tabla, la
etapa carga ese archivo antes de los comandos de datos y de los datos sintéticos (`dump.go`, subpaquete `sqldump`).

- **Elección:** el archivo que crea más tablas, y cuenta doble la que recibe filas; gana el que nombra el README si no es una
  parte pequeña. Se suman los que crean otras tablas y los que solo las llenan. Uno que repite una tabla es otra versión y no
  entra. Orden: por número y después de los que crean las tablas a las que apunta; los datos, al final.
- **Fuera:** otro motor (por contenido o por nombre), carpetas de migraciones, pruebas, dependencias y resultados de
  compilación, nombres de Flyway, scripts de deshacer o actualizar, enlaces y archivos de más de 64 MB.
- **Todo cae en `app`:** se quitan `CREATE DATABASE`, `USE`, `\connect` y el nombre de la base delante de cada tabla; también
  usuarios, permisos, ajustes del servidor, lectura de archivos, transacciones, bloqueos y órdenes del cliente (`\!`, `source`).
  El texto de las filas no se toca. En MySQL se carga con el usuario del sandbox, que solo puede escribir en `app`.
- **Errores:** una sentencia que falla es un aviso y el resto se carga. `report.json` lleva `dump` con archivos, tablas,
  sentencias fallidas y si hubo que reiniciar.
- **Reinicio:** si la portada sigue dando 5xx 10 segundos después, se reinicia el contenedor de la aplicación. No se hace si ese
  contenedor publica su propio puerto (solo sin aislamiento), porque Docker le daría otro.
- **Comandos de `config.yml`:** van después del archivo, salvo que ellos creen las tablas (nombran un `.sql`, `migrate`, `schema`…).
- **Aviso de usuarios:** sin mecanismo para el framework, ya no pide crear el usuario si los datos vinieron del proyecto.

Pruebas: U en `sqldump`, `dump_test.go` y `web_internal_test.go`; I `TestDAT01_1_SQLFileOfTheProjectOnMySQL` y `...OnPostgres` con
los motores reales: pasan. A mano con `My-Blog-layui` en el sandbox cerrado: 8 tablas sin errores, el inicio de sesión por `POST`
pasa de error interno a correcto y un visitante ve entradas, categorías y etiquetas.

Límites: una base con alguna tabla ya no se toca, aunque le falten otras. No se leen `.sql.gz` ni los datos partidos en varios
archivos de una misma tabla. Varias bases de un proyecto acaban en una sola. Un archivo que no es UTF-8 se lee como Latin-1 (GBK
sale mal). No se detecta una aplicación que guardó el fallo pero responde 200. El reinicio se probó a mano, no con un proyecto
que lo necesitara.

**Datos que caben (HU-DAT-03, 2026-12-24):** al repetir el sondeo, un solo valor rechazado por la base detenía toda la corrida. Los decimales respetan las cifras
de su columna, los valores forzados a ser distintos respetan su longitud, y las claves únicas se comparan sin mayúsculas ni acentos, como hace MySQL. Si
la base rechaza una tabla por una regla que no se ve en su esquema, queda vacía con un aviso y las demás se llenan.

## Cuarta medición a ciegas (2026-12-25)

Resultados y causas en `corrida-proyectos-reales.md` (undécima corrida); pruebas en `pruebas/HU-DAT-01.json`, `HU-DAT-03.json` y `HU-DAT-04.json`.

**Archivos nuevos**

| Archivo | Para qué | Exporta |
| --- | --- | --- |
| `tableuser.go` | contraseña cifrada como lo hace el proyecto, y usuario de prueba en una fila generada | — |
| `synth/user.go` | elige la tabla y la fila del usuario | `User`, `TakeUser` |
| `synth/flags.go` | valores de las columnas de sí o no | — |

**Decisiones**

- **Usuarios sin mecanismo (HU-DAT-04):** si no hay comando para crear usuarios y Bunji llenó la tabla, el usuario de prueba toma una de las filas generadas.
  El resto de la fila ya cumple las reglas de la base. Nunca se toca una fila del proyecto.
- **Contraseña:** la cifra la aplicación, en su contenedor y con su librería: `bcrypt` en Node; `password_hash`, `md5` o `sha1` en PHP; Werkzeug o `bcrypt` en
  Python. `md5` y `sha1` solo valen si el código cifra la contraseña sola: con otro dato mezclado, el usuario no podría entrar.
- **Tabla del rol:** con una tabla de administradores y otra de clientes, cada usuario va a la suya. Se activa la cuenta y se marca el administrador si
  hay columnas para eso.
- **Indicadores (HU-DAT-03):** lo que esconde el sistema (mantenimiento, bloqueado, borrado) es siempre falso, y lo que lo muestra es cierto en la mayoría de
  las filas. Las fechas como `deleted_at` quedan vacías si admiten nulo.
- **Tabla de sesiones (HU-DAT-01):** una base que solo tiene la tabla del almacén de sesiones cuenta como vacía, y se carga el `.sql`.

**Límites**

- La tabla de usuarios se reconoce por su nombre y el de sus columnas, en inglés o español, y necesita una clave primaria de una columna.
- Sin una forma de cifrar reconocida, o si el texto cifrado no cabe en la columna, queda el aviso de crear el usuario a mano.
- Los indicadores se reconocen por el nombre: uno con otro nombre recibe sí o no al azar.
