# Módulo `pack` y comandos `bunji package` / `bunji deploy` (H7, HU-EMP-01 a 05)

`internal/pack` arma el paquete de la última ejecución y lo despliega con Docker Compose. `internal/manifest`
(solo importa `model`) escribe y verifica `manifest.json`; `bunji-replica serve --package` lo verifica al arrancar.

## Paquete (`bunji package [ruta] [--out carpeta] [--replica-image imagen]`)

| Archivo | Componente del manifiesto |
| --- | --- |
| `images.tar`, `compose.yml`, `files/` | `system-images` (cada servicio fijado por ID de imagen `sha256:…`) |
| `replica.tar` | `replica-server` y `agent` (el agente corre dentro de `bunji-replica`) |
| `model/` | `published-model`: el modelo con las decisiones actuales de `.bunji/review.yml` |
| `data/bunji.sql` o `data/NO-DATABASE.txt` | `data-template` |
| `deploy.yml`, `recipe.yml` | `configuration` |

Versión: `<12 primeros del SHA>-<versión de bunji>`. El `compose.yml` del paquete sale del compose que generó la
ejecución (método Railpack): quita nombre de proyecto, puertos, `build` y etiquetas `bunji.run` (para que el barrido
de ejecuciones no lo borre), fija cada imagen con `pull_policy: never`, monta `data/bunji.sql` en
`/docker-entrypoint-initdb.d` y agrega `bunji-replica` delante del servicio que publicaba el puerto. La key solo
aparece como `${ANTHROPIC_API_KEY:-}` (y las demás variables posibles); nunca su valor.

## Despliegue (`bunji deploy <paquete> [--dir carpeta] | --rollback <versión>`)

Carpeta del despliegue: `deploy.yml` (se copia del paquete la primera vez y luego se conserva), `versions/<versión>/`,
`current`, `logs/<versión>/`. Orden: verificar el manifiesto, validar `deploy.yml` con el esquema (falla antes de
levantar nada), revisar que el puerto esté libre (solo en el primer despliegue), `docker load` de los dos `.tar`,
`docker compose up -d --wait`, y `bunji-replica token create` dentro del contenedor para imprimir el enlace. Ante
un fallo se nombra cada servicio no sano y se guardan sus logs. El proyecto compose es estable por carpeta, así una
versión nueva reemplaza a la anterior y el rollback vuelve a levantar `versions/<versión>/compose.yml`.

## Pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-EMP-01.1 | I | pasa con sistema sintético (F-LAR: BL-001) | `TestEMP02_DeployAPackageWithDocker`, `TestPackageHasTheSixComponents` |
| T-EMP-01.2 | U | pasa | `TestEMP01_2_ManifestVersionAndHashes` |
| T-EMP-01.3 | I | pasa | `TestEMP01_3_AlteredPackageIsRefused`, `TestEMP01_3_AlteredPackageDoesNotStart` |
| T-EMP-02.1/02.2 | A | no ejecutadas (F-LAR); variante I pasa | `TestEMP02_DeployAPackageWithDocker` |
| T-EMP-02.3 | I | pasa | `TestEMP02_3_BusyPort` |
| T-EMP-03.1 | U | pasa | `TestEMP03_1_PackageHasNoKey`, `TestEMP03_1_ComposeHasNoKey` |
| T-EMP-03.2/03.3 | A | no ejecutadas (key, F-LAR) | — |
| T-EMP-04.1 | I | pasa | `TestEMP04_1_ReplicaUnderBasePath` |
| T-EMP-04.2 | I | no ejecutada (depende de HU-REP-05/06) | — |
| T-EMP-04.3 | U | pasa | `TestEMP04_3_InvalidPortNamesTheField`, `TestDeployRefusesAnInvalidConfiguration` |
| T-EMP-05.1/05.2 | A | no ejecutadas (F-LAR); variante I pasa | `TestEMP05_UpgradeAndRollbackWithDocker` |

Las pruebas I usan Docker real con imágenes ya fijadas en el repo (Postgres 17, nginx) y construyen la imagen de
`bunji-replica` desde el código.

## Decisiones y límites del MVP

- **Solo `.tar`, sin registro.** El diseño RP-06 pide publicar en un registro por defecto y `.tar` como opción. Se
  implementó solo el `.tar` (`images.tar`, `replica.tar`): todo despliega sin red ni credenciales. Publicar en un
  registro queda pendiente.
- **Imágenes por ID (`sha256:…`).** Un `docker save`/`load` no conserva los digests de registro; el ID sí, y
  Compose lo acepta como imagen con `pull_policy: never` (probado).
- **Solo método Railpack.** Un sistema levantado con el compose del propio proyecto da un error claro: su compose
  depende de rutas y `build` del repositorio.
- **Plantilla de datos = volcado SQL al empaquetar.** Requiere que el sistema siga arriba (`bunji generate
  --keep-running`); si no, el error lo dice. Postgres, MySQL y MariaDB; SQLite u otros motores quedan con la nota
  `NO-DATABASE.txt` y los datos que traiga la imagen.
- **Una sesión compartida.** El contenedor por sesión del diseño (HU-REP) no está; el paquete levanta una sola
  instancia del sistema.
- **`bunji deploy` es un comando del CLI.** La prueba "máquina limpia con Docker" necesita además el binario
  `bunji` en esa máquina (un solo archivo estático). No se agregó un script de despliegue sin `bunji`.
- **Imagen de la réplica.** `bunji package` usa `bunji-replica:<versión>`; si falta, la construye desde el binario
  `bunji-replica` junto a `bunji` o en el `PATH` (`FROM alpine:3.20`, por `wget` del healthcheck).
- **Modos de archivo.** Los montajes del paquete conservan los permisos del origen y el volcado queda legible
  (0644): Postgres y nginx leen como otro usuario.
- **Mantenimiento de pruebas.** `TestNotImplementedCommands` ya no incluye `package` (ahora existe); el criterio
  T-CLI-05.2 sigue cubierto con `init` y `generate`.

## Direcciones de base escritas en el código, en el despliegue (2026-12-24)

- **Sin sesiones:** el paquete copia los ganchos de `mongo.go` y `sql.go` a `files/` y el despliegue los monta en la
  misma ruta y con las mismas variables que el sandbox. Ya era así; ahora lo comprueban pruebas U e I.
- **Con sesiones:** el guardia de Docker rechaza montajes, así que `bunji package` crea una imagen derivada de la del
  servicio web (`FROM` esa imagen, `COPY` del gancho SQL a `/etc/bunji/…`; `internal/pack/hooks.go`). `compose.yml`,
  `session.json`, el manifiesto e `images.tar` usan el ID de esa imagen. El guardia no cambia.
- `HookImager` (`AddFiles`) es una interfaz aparte de `Docker`; `ExecDocker` la cumple. Si la aplicación necesita el
  gancho y no se puede poner en la imagen, empaquetar falla con un error claro.
- **MongoDB:** las sesiones no clonan sus datos: todos los enlaces usan el servicio del despliegue, que empieza vacío.
  Su gancho se sigue quitando en las sesiones. El manifiesto lo advierte en la nota de `data-template`, que solo
  muestra `bunji package --json`: falta que la CLI la imprima en su salida normal.
- **Límite encontrado, sin corregir:** un sistema generado con aislamiento y simuladores no se puede empaquetar:
  `Render` rechaza el montaje absoluto de `simulators/trust/ca.pem`. Además, su entrada es el servicio `gateway`, que
  las sesiones tomarían como plantilla en lugar de la aplicación.
- Pruebas: `hooks_test.go` (U) y `session_hooks_integration_test.go` (I: Node con MySQL y Python con PostgreSQL, con y
  sin sesiones).

## Paquetes de ejecuciones reales (HU-EMP-01, 2026-12-24)

**Problema:** ninguna ejecución normal de `bunji generate` se podía empaquetar. El sandbox cerrado monta los simuladores con rutas absolutas de la
máquina del dev, y el empaquetador las rechaza. Las pruebas no lo vieron porque usaban un compose sin simuladores.

- **Simuladores (`closed.go`):** viajan con una autoridad propia, creada al empaquetar y válida 10 años. La clave de la ejecución no sale de la máquina.
  La red cerrada pasa de `10.77.` a `10.78.`, para poder desplegar con el sandbox encendido.
- **Sesiones:** cada enlace ejecuta la aplicación y no el gateway, con los simuladores como DNS. El guardián de Docker exige exactamente ese DNS.
- **Datos en archivos (`state.go`):** lo que la aplicación escribió en su carpeta (SQLite, imágenes de los seeders) se añade a la imagen de cada
  componente, con su dueño. Antes una aplicación con SQLite llegaba sin tablas. No se copian registros, temporales, sesiones ni archivos `.pid`.
- **Valores con `$`:** el contenedor de una sesión los recibía duplicados.
- **Prueba con Docker:** `TestEMP01_1_ClosedRunWithDocker`, con y sin sesiones: datos de SQLite, simulador por HTTPS y aislamiento entre visitantes.
- **Límite:** empaquetar exige ahora la ejecución encendida (`--keep-running`) también sin servicio de base de datos.

**Primer recorrido completo con un proyecto real (f-lar, 2026-12-24):** generar, empaquetar, desplegar y entrar con un navegador. Corrigió:

- **HU-EMP-05:** el mismo commit vuelto a empaquetar no se desplegaba y se anunciaba como éxito. Ahora es otra versión, con parte de su hash en el
  nombre, y la anterior queda para `--rollback`.
- **HU-EMP-05:** una versión nueva conservaba la base de datos de la anterior; ahora carga la plantilla de su paquete.

## Datos de MongoDB en el paquete (HU-EMP-01, 2026-12-24)

**Problema:** el volcado solo conocía SQL. Una aplicación con MongoDB llegaba al cliente con la base vacía, y todos los enlaces compartían esa base.

- **Datos (`mongo.go`):** `bunji package` guarda todas las bases de MongoDB, con cualquier nombre, en `data/bunji-mongo.archive` (`mongodump --archive`
  dentro del contenedor). La imagen las carga en su primer arranque con `data/bunji-mongo.sh`.
- **Healthcheck:** mientras carga los datos, el servidor solo escucha en `127.0.0.1`. La comprobación del paquete usa el nombre del contenedor, para que
  una aplicación que se cierra si no conecta no arranque antes de tiempo.
- **Sesiones:** cada enlace tiene su propio MongoDB (ver `replica.md`) y la imagen de la sesión lleva el gancho para direcciones escritas en el código.
- **Guardián de Docker:** recibe `--project <proyecto>-<servicio de MongoDB>`, y así su prefijo es exactamente el del contenedor de MongoDB. Sin eso
  dejaría ejecutar comandos en cualquier contenedor del despliegue.
- **Límite:** si la aplicación usa MongoDB y además una base SQL, las sesiones comparten MongoDB, ahora con los datos de la ejecución. El manifiesto lo
  advierte y `bunji package` también lo muestra en su salida normal. Clonar ambas exige que `cmd/bunji-replica/sessions.go` acepte dos prefijos.
- **Pruebas:** `mongo_test.go` (U) y `mongo_integration_test.go` (I, Node con el driver `mongodb`, dirección en variable y en el código, con y sin sesiones).
