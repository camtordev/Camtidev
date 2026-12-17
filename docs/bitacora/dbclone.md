# Módulo dbclone

## HU-DAT-05 — Base plantilla y clonación por sesión

Estado: hecha en lo que corre sin Docker; las I con las imágenes oficiales están escritas y faltan por correr.

### Paquete `internal/dbclone` (sin importar módulos de dominio; lo comprueba `archtest`)
- `Cloner{MakeTemplate, Clone, Drop}`, `Target{DSN, Database, Method, Duration}`, `Runner` (comando en el contenedor de
  la base, lo da el llamador), `Clock`, `Config`, `New(Config)`, `ErrBadName`. Nombre de clon validado `[a-z][a-z0-9_]{0,40}`
  (se interpola en SQL) y cada clon queda en `clones.jsonl` con `{name, method, duration_ms, time}`.
- `postgres.go`: `ALTER DATABASE … IS_TEMPLATE true ALLOW_CONNECTIONS false`, `CREATE DATABASE … TEMPLATE`,
  `DROP DATABASE … WITH (FORCE)`. Método `template-database`.
- `mysql.go`: `mysqldump`/`mariadb-dump --single-transaction --routines --triggers` una sola vez; el usuario de la
  aplicación queda con solo `SELECT` sobre la plantilla; clon = `CREATE DATABASE` + restaurar el volcado. Método `dump-restore`.
- `sqlite.go`: plantilla = copia del archivo con permisos 0444; clon = copia 0600. Método `file-copy`.
- `seed.Preparer.Cloner(sys, db, clock, clones)` (`internal/seed/clone.go`) arma el `Cloner` sobre `System.Exec` del
  servicio de la base. El método `Clone` del plan se expone así y no como parte de la interfaz `Seeder`, para no romper a sus implementaciones.

### Pruebas
- T-DAT-05.1 (U) SQLite: la plantilla queda 0444 (el intento de escritura solo se verifica fuera de root, que ignora los permisos). I en PostgreSQL y MySQL reales: escrita (`integration_test.go`).
- T-DAT-05.2 (U) SQLite con motor real: una fila en un clon no aparece en el otro ni en la plantilla. I con PostgreSQL y MySQL escrita.
- T-DAT-05.3 (U) método registrado por motor (SQLite, PostgreSQL y MySQL con ejecutor simulado; el cloner del seed elige por motor).
- T-DAT-05.4 (U) diez clonaciones → diez líneas con su duración (reloj inyectado que avanza 7 ms por lectura).
- Pendiente: correr las I (Docker) y el uso desde `replica` (H8).

## Corrección del arnés de T-DAT-05 en MySQL (2026-12-17)

La primera corrida real con Docker falló en `TestDAT05_MySQLDumpAndRestore`: el cliente `mysql` escribe
"Using a password on the command line interface can be insecure" y el runner de prueba devuelve la salida combinada.
Se cambió solo el ayudante de la prueba para pasar la contraseña por `MYSQL_PWD`; la aserción (2 filas en `s_a`,
1 en `s_b`) no cambió. El código de producción no lee la salida de `mysql`, así que no le afecta. Pasa con Docker.
