# Bloqueos

Cada bloqueo lleva ID (`BL-NNN`), historia afectada, descripción, análisis, opciones posibles y qué se
hizo mientras tanto.

## BL-001 — Laravel (pingcrm) no se puede construir en la sesión en la nube

- **Historia afectada:** H0 (P1), proyecto `inertiajs/pingcrm`; app de demo elegida en D-10.
- **Descripción:** `composer install` descarga los paquetes como zip desde la API de GitHub
  (`api.github.com`, `codeload.github.com`), y el proxy de salida de esta sesión responde 403 para
  repositorios que no están conectados a la sesión.
- **Análisis:** no es un fallo de la cascada ni del proyecto. Con `--prefer-source` Composer clona cada
  paquete con git (que sí funciona), pero el historial completo de unos 120 paquetes llenó el disco de la
  sesión (unos 20 GB) y se abandonó. Probar espejos de Packagist fue bloqueado por los permisos de la
  sesión, porque equivale a rodear la restricción de GitHub.
- **Opciones:** (1) correr pingcrm en la máquina del dev o en un entorno con acceso normal a GitHub;
  (2) que el dev amplíe el acceso de red del entorno; (3) usar como demo un proyecto cuyas dependencias
  vengan de registros accesibles (npm, Maven Central, PyPI).
- **Mientras tanto:** se revirtió el ajuste de Composer en `spikes/p1`; se sigue con los proyectos que usan
  npm y Maven.
- **Actualización (2026-12-24):** en la sesión actual Composer sí descarga. pingcrm, laragigs, inventory-management-system y F-LAR se
  construyen, y T-EJE-02.1 y 02.2 pasan. Quedan por correr las demás pruebas I y A de F-LAR.

## BL-002 — Java/Maven (petclinic-reactjs) no se puede construir en la sesión en la nube

- **Historia afectada:** H0 (P1), proyecto `spring-petclinic/spring-petclinic-reactjs`.
- **Descripción:** la cascada resolvió el primer fallo (`./mvnw` deduce mal `JAVA_HOME` desde el shim de
  mise; se respondió con `JAVA_HOME` como variable de construcción). Luego Maven falla con
  `unable to find valid certification path to requested target`: Java no usa el certificado PEM del proxy
  ni `HTTPS_PROXY`.
- **Análisis:** hace falta un truststore Java con la CA del proxy dentro de los contenedores de
  construcción; esa acción fue bloqueada por los permisos de la sesión. No es un fallo de la cascada.
- **Opciones:** (1) que el dev autorice esa acción o amplíe la red del entorno; (2) correr el proyecto en la
  máquina del dev; (3) usar proyectos cuyas dependencias se descarguen sin Java (npm, PyPI).
- **Actualización (2026-12-24):** resuelto en la sesión para las pruebas: `executiontest.SessionPatcher` importa la CA de la sesión en el
  almacén de Java durante la construcción. No entra en el producto. OnlineShop y F-RS se construyen.
- **Mientras tanto:** se revirtió el cambio del truststore; se conservan la detección de `server.port`, la
  pregunta por fallo de construcción y el paso de variables a Railpack como secrets de BuildKit.

## BL-003 — El servidor de réplica no puede usar el paquete raíz `i18n`

- **Historia afectada:** HU-REP-07, HU-REP-08, HU-AGE-06 (textos es/en del servidor de réplica y del agente).
- **Descripción:** la regla de dependencia de `cmd/bunji-replica` (D-01) permite `internal/i18n`, pero no el
  paquete raíz `i18n/`, que embebe los archivos de traducción. `internal/archtest` lo rechaza.
- **Análisis:** D-01 separó el cargador (`internal/i18n`) de los datos (`i18n/`) y no previó que los datos
  también son un paquete Go.
- **Opciones:** (1) agregar `i18n` (datos) a la lista permitida de D-01; (2) mover el `go:embed` de los
  archivos a `internal/i18n`; (3) mantener textos propios de la réplica.
- **Mientras tanto:** los textos de la réplica, el agente y el widget viven en `internal/replica/locales`, con
  una prueba de paridad de claves es/en. Requiere decisión del dueño.

## BL-004 — F-UNK es Ruby y el binario no trae la gramática de Ruby

- **Historia afectada:** HU-ANA-06, T-ANA-06.1 (extraer las rutas de F-UNK con un adaptador agregado al binario compilado).
- **Descripción:** F-UNK es una app Sinatra (Ruby). Un adaptador del usuario ya logra que deje de ser `desconocido`
  (regla de stack en la carpeta del usuario), pero extraer sus rutas con tree-sitter necesita la gramática de Ruby, y el
  binario solo trae php, java, javascript, typescript y tsx. La propia historia lo dice: un lenguaje nuevo exige
  recompilar.
- **Análisis:** agregar `tree-sitter/tree-sitter-ruby` es una dependencia fuera del stack tecnológico de la
  especificación, así que es un bloqueo. Cambiar F-UNK a Node rompería T-ANA-01.4 (evidencia `Gemfile`).
- **Opciones:** (1) autorizar la dependencia `tree-sitter-ruby` (el dueño); (2) crear un segundo fixture sin adaptador
  en un lenguaje ya soportado y apuntar T-ANA-06.1 a él; (3) dejar la prueba parcial.
- **Mientras tanto:** T-ANA-06.1 comprueba lo que sí se puede: el binario ya compilado lista el adaptador del usuario, F-UNK
  pasa a `sinatra` y el cargador dice que Ruby no está compilado. La prueba equivalente con un framework de JavaScript
  (koa) cubre la extracción de rutas sin recompilar (`TestANA06_UserAdapterIsAppliedWithoutRecompiling`).

## BL-005 — La sesión del 2026-12-17 no puede construir imágenes con Railpack

- **Historia afectada:** todas las pruebas I y A que levantan un fixture con Railpack (F-DEMO, F-CMP, F-INC):
  HU-EJE, HU-DAT, HU-EXP (incluidas T-EXP-02.1, 02.2 y 02.4).
- **Descripción:** el proxy de salida de esta sesión rechaza con 403 `pkg-containers.githubusercontent.com` (donde
  `ghcr.io` sirve las capas de `ghcr.io/railwayapp/railpack-frontend:v0.43.0`) y `mise.jdx.dev` (versiones de Node
  que consulta Railpack). Railpack 0.43.0 sí quedó instalado y Docker funciona con el proxy.
- **Análisis:** es la configuración de red de la sesión, no un fallo del producto. Sesiones anteriores corrieron estas
  pruebas en verde con el arreglo `BUNJI_TEST_BUILD_PROXY`/`BUNJI_TEST_BUILD_CA`.
- **Opciones:** (1) permitir esos dos hosts en la red de la sesión (el dueño); (2) correr la suite I/A en una
  máquina con red normal (D-15).
- **Mientras tanto:** las historias se cierran con sus pruebas U en verde y las A escritas; el resultado A queda «sin
  correr (BL-005)» en `pruebas/`.

## BL-006 — Las pruebas E y H10 necesitan la API key del dueño

- **Abierto:** 2026-12-17.
- **Qué falta:** las pruebas `-tags eval` (agente con LLM real) y la validación con proyectos reales de H10 llaman al
  proveedor de LLM. La key se lee solo de la variable de entorno; no está en la sesión y no se pide en el chat.
- **Qué está listo:** las pruebas E compilan (`go vet -tags eval`); H10 no tiene código nuevo pendiente fuera de las
  corridas.
- **Para levantarlo:** el dueño corre `go test -tags eval ./...` y el flujo de H10 en su máquina con la key exportada.

## BL-007 — Los recursos de CDN ocultan casi toda la app en la réplica

- **Resuelto (2026-12-23) por D-17:** el dueño eligió la opción (1). Ver la nota bajo CA-EXP-05.1 en la especificación.

- **Abierto:** 2026-12-23. **Historias afectadas:** HU-EXP-05 (CA-EXP-05.1) y HU-REV-01 (ocultar pantallas con errores).
- **Descripción:** el sandbox no tiene Internet por diseño (HU-EJE-09). Una app que carga Bootstrap o moment.js desde un
  CDN tiene en **cada** página peticiones fallidas y, a veces, errores de JavaScript derivados («moment is not
  defined»). CA-EXP-05.1 marca esas pantallas «con errores» y la revisión las oculta. En microblog el modelo tenía 41
  pantallas y 13 estados; el publicado quedó con 18 pantallas y 1 estado. En flasky, 10 estados y 16 campos pasaron a 0.
- **Análisis:** el producto cumple la especificación; el resultado no es útil. Un recurso externo que falla por el
  aislamiento no es un defecto de la app.
- **Opciones:** (1) distinguir las peticiones a hosts externos (otro origen que el sistema) y registrarlas como
  «recurso externo no disponible», sin marcar la pantalla con errores; (2) servir los recursos de CDN más comunes desde
  un simulador; (3) dejarlo así y que el dev muestre las pantallas a mano en `review.yml`. (1) cambia la lectura de
  CA-EXP-05.1, por eso lo decide el dueño.
- **Mientras tanto:** sin cambios en el producto. El login ya no se rechaza por estos recursos (corregido en
  HU-EXP-01, porque la especificación no lo pide).

## BL-008 — Django con `ALLOWED_HOSTS` fijo rechaza al navegador de la exploración

- **Resuelto (2026-12-23) por D-18:** el dueño eligió que el navegador entre por el gateway. Se hizo sin reescribir
  `Host` a un valor fijo: el navegador usa el gateway como proxy y abre la dirección del host, así las URL absolutas
  que genere la app también funcionan.

- **Abierto:** 2026-12-23. **Historia afectada:** HU-EXP-01 (CA-EXP-01.1).
- **Descripción:** `mdn/django-locallibrary-tutorial` fija `ALLOWED_HOSTS = ['.railway.app', '.pythonanywhere.com',
  '127.0.0.1']` en el código. El navegador llega a la app por la IP interna del contenedor y Django responde
  `400 DisallowedHost` en todas las páginas; no hay formulario de login y no se explora nada. El chequeo de salud pasa
  porque entra por el gateway con `Host: 127.0.0.1`.
- **Análisis:** el agente de reparación no puede arreglarlo (solo cambia la receta, no el código). Muchos proyectos
  Django en modo de desarrollo aceptan `localhost` y `127.0.0.1`.
- **Opciones:** (1) que el navegador entre por el gateway y este reescriba `Host` a `127.0.0.1` o `localhost`;
  (2) abrir la app con el nombre `localhost` mapeado a su IP (`--host-resolver-rules`); (3) un campo de configuración
  para el host de la exploración. Las tres cambian cómo el navegador llega al sistema (HU-EJE-09 / HU-EXP), por eso
  las decide el dueño.
- **Mientras tanto:** sin cambios. La corrida termina sus 11 etapas con el cerebro solo de las rutas del código.


## BL-009 — `laragigs` (PHP 8.0) no se puede construir con Railpack

- **Abierto:** 2026-12-23. **Historia afectada:** HU-EJE-04 (corrida de 20 proyectos).
- **Descripción:** `composer.json` pide PHP `^8.0.2` y sus dependencias no admiten 8.2 o posterior. Railpack 0.43 toma la
  versión de `composer.json`, ignora `RAILPACK_PHP_VERSION` y su imagen de PHP (FrankenPHP) solo existe desde 8.2.
- **Opciones:** (1) un proyecto con esa versión trae su propio compose o Dockerfile; (2) una receta con otra imagen base para
  PHP antiguo; (3) aceptarlo como límite y decirlo en el mensaje de error.
- **Mientras tanto:** queda fuera de la corrida; los otros 19 proyectos terminan.
- **Resuelto (2026-12-24):** `RAILPACK_PACKAGES=php@8.2` sí elige la imagen, y los paquetes se resuelven otra vez dentro de los límites de
  `composer.json`, que admite PHP 8.2. Termina sin ayuda.

## BL-010 — T-EJE-02.3 y T-EJE-08.1 esperan una entrada distinta

- **Abierto:** 2026-12-24. **Historias afectadas:** HU-EJE-02, HU-EJE-08.
- **Descripción:** `TestEJE02_3_FrontendReachesBackend` (F-RS) espera `sys.Web == "frontend"` y `TestEJE08_1` (F-SPLIT) espera `"gateway"`
  para el mismo tipo de proyecto. La primera se escribió antes del gateway de HU-EJE-08 y nunca había corrido (BL-002).
- **Análisis:** el resto de T-EJE-02.3 pasa: los dos componentes se construyen y el frontend alcanza el backend, que es lo que pide
  CA-EJE-02.3. Con el gateway, la entrada es `gateway`.
- **Opciones:** (1) que la prueba de HU-EJE-02 espere `gateway` (recomendada); (2) que `Web` nombre al frontend, y entonces falla la de
  HU-EJE-08.
- **Resuelto (2026-12-24):** el dueño autorizó la opción 1. T-EJE-02.3 espera `gateway` y las dos pruebas pasan con Docker real.

## BL-011 — T-EJE-07.1 encola un trabajo de un cliente que no existe

- **Abierto:** 2026-12-24. **Historia afectada:** HU-EJE-07.
- **Descripción:** `TestEJE07_1_QueuedJobIsProcessed` encola `RecordCustomerActivity(1)` sin crear antes el cliente 1, y la clave foránea de
  `activity_log` en F-LAR rechaza la fila. No había corrido hasta hoy (BL-001).
- **Análisis:** descubrió dos fallos reales del producto, ya corregidos: ningún proceso de fondo llegaba a ejecutarse y, al terminar bien, no
  volvía. Con ellos arreglados el trabajador procesa el trabajo, y solo falla por la clave foránea.
- **Opciones:** (1) que la prueba ejecute `db:seed` antes de encolar (recomendada); (2) quitar la clave foránea del fixture.
- **Mientras tanto:** no se tocó. `TestEJE07_1_QueuedJobOfAnExistingCustomer` comprueba el criterio con el cliente creado, y pasa.
- **Resuelto (2026-12-24):** el dueño autorizó la opción 1: la prueba carga los datos de ejemplo antes de encolar.

## BL-012 — `TestReplicaFDemo` no cuenta con el historial de preguntas ni con la regla `unique`

- **Abierto:** 2026-12-24. **Historias afectadas:** HU-AGE-01, 03, 04, 09 y 10.
- **Descripción:** al ejecutarla entera fallan 6 de sus partes. Cinco piden al proveedor simulado una respuesta para la pregunta sin historial, y
  desde HU-AGE-09 la pregunta real lleva las anteriores de la sesión. La sexta (T-AGE-03.1) espera las reglas `email` y `required` del correo
  de F-DEMO, y Bunji ahora encuentra también `unique`, que es correcta.
- **Análisis:** ejecutadas una por una, las cinco primeras pasan. No es un fallo del producto.
- **Opciones:** (1) que cada parte abra una sesión nueva y que T-AGE-03.1 espere también `unique` (recomendada); (2) dejarla en rojo.
- **Mientras tanto:** no se tocó.
- **Resuelto (2026-12-24):** el dueño autorizó la opción 1: cada parte abre una sesión nueva y T-AGE-03.1 espera también `unique`.

## BL-013 — Un error de JavaScript repetido en todas las páginas oculta la aplicación entera

- **Abierto:** 2026-12-24. **Historias afectadas:** HU-EXP-05 (CA-EXP-05.1) y HU-REV-01 (CA-REV-01.2).
- **Descripción:** `urlhub` lanza en cada página el mismo error, `First argument must be a String, HTMLElement…`, de un script de su plantilla
  común. Las páginas funcionan. Cada una queda «con errores» y la revisión las oculta: de 90 estados se publican 7.
- **Análisis:** el producto cumple la especificación, pero el resultado no es útil, como en BL-007. Un error que sale igual en casi todas las
  páginas es de la plantilla y no distingue una pantalla rota de una sana.
- **Opciones:** (1) si el mismo error de JavaScript sale en la mayoría de las páginas visitadas, se informa una vez como fallo de la aplicación
  y no marca cada pantalla (recomendada); (2) dejarlo así, y que el dev muestre las pantallas a mano en `review.yml`; (3) mostrar con
  advertencia toda pantalla cuyo único problema sea un error de JavaScript.
- **Mientras tanto:** sin cambios. El cerebro sí incluye esas páginas, sus campos y sus reglas.
- **Resuelto (2026-12-24):** el dueño eligió la opción 1 (D-19).

## BL-014 — `.env.sample`, `.env.dist` y `.env.template` no llegan a la copia del proyecto

- **Abierto:** 2026-12-24. **Historias afectadas:** HU-ING-01 (CA-ING-01.2), HU-ANA-01 y HU-EJE-06.
- **Descripción:** CA-ING-01.2 dice que ningún `.env.*` se copia, salvo `.env.example`. Muchos proyectos usan otro nombre para el mismo archivo
  (`eduzen/website` tiene `.env.sample`), y Bunji trabaja solo con la copia.
- **Análisis:** son archivos de ejemplo, publicados por el autor, pero el criterio es literal y protege de copiar secretos.
- **Opciones:** (1) ampliar la excepción a `.env.sample`, `.env.dist` y `.env.template` (recomendada; en `ingest.Excluded` es una línea); (2) dejarlo así.
- **Mientras tanto:** todo el que leía `.env.example` acepta ya esos nombres y los que no empiezan por `.env.` (`env.example`, `example.env`…), que sí se
  copian. Requiere decisión del dueño.
- **Resuelto (2026-12-24):** el dueño eligió la opción 1 (D-20).

## BL-015 — Una pantalla que falla solo para un rol se oculta a todos

- **Abierto:** 2026-12-25. **Historias afectadas:** HU-EXP-05 (CA-EXP-05.1) y HU-REV-01 (CA-REV-01.2).
- **Descripción:** en `hotel-django` el administrador ve bien 23 de sus páginas, pero el huésped recibe un error 500 en ellas, porque al autor le
  faltan plantillas de ese rol o no comprobó el permiso. La pantalla queda «con errores» y la revisión la oculta: de 137 estados se publican 5.
- **Análisis:** el producto cumple la especificación. El fallo es del autor y es real, pero solo para ese rol; para los demás la pantalla sirve.
- **Opciones:** (1) si algún rol ve la pantalla sin errores, el fallo de los otros se informa en su acceso y no la oculta (recomendada); queda «con
  errores» solo si falla para todos los que llegan a ella; (2) dejarlo así, y que el dev muestre las pantallas a mano en `review.yml`.
- **Mientras tanto:** sin cambios.
- **Resuelto (2026-12-25):** el dueño eligió la opción 1 (D-21).

## BL-016 — Páginas que funcionan y quedan ocultas por un error de JavaScript

- **Historia afectada:** HU-REV-01 (CA-REV-01.2), HU-EXP-05 (CA-EXP-05.1).
- **Descripción:** una pantalla «con errores» queda oculta por defecto. Eso incluye las que se muestran bien y solo tienen
  un error de JavaScript no capturado o una petición fallida. Si esa pantalla es la portada, se pierde con ella el camino a
  todas las demás.
- **Análisis:** en los 48 proyectos con análisis guardado hay 85 pantallas ocultas; 32 lo están solo por ese motivo (27 por
  un error de JavaScript y 5 por una petición fallida). Algunos de esos análisis son anteriores a D-19. En `E-Shop-Using-PHP`
  la portada tiene `$ is not defined`: el cerebro conoce los enlaces a 14 pantallas y solo puede guiar desde la portada a 1 de 17.
- **Opciones:**
  1. Publicarlas «con advertencia» (estado que ya existe) cuando el servidor respondió bien y la página tiene contenido y
     controles; el error se sigue informando con su evidencia. Las que dan 5xx, salen en blanco o exceden el tiempo siguen
     ocultas. **Recomendada.**
  2. Hacerlo solo con la portada.
  3. Dejarlo como está; el dev las muestra a mano en `review.yml`.
- **Relación con BL-013:** esta solución era allí la opción 3, y el dueño eligió la 1 (D-19) por recomendación nuestra. D-19 solo
  cubre el error que se repite en más de la mitad de las páginas, con 5 o más; no cubre el de una sola página, como esta portada.
- **Mientras tanto:** no se cambió nada. Cambiar el valor por defecto contradice el texto de CA-REV-01.2, así que lo decide el
  dueño.
- **Resuelto (2026-12-25):** el dueño eligió la opción 1 (D-22).

## BL-017 — Los proyectos que usan Redis no tienen dónde conectarse

- **Abierto:** 2026-12-25. **Historias afectadas:** HU-ANA-01, HU-EJE-02 y HU-EJE-06.
- **Descripción:** Bunji pone en el sandbox la base de datos, el correo, el login y el almacenamiento simulados, pero no Redis. La
  especificación no lo menciona. `incubator` (Django 6) arranca y casi todas sus páginas fallan: de 41 se visitan 2.
- **Análisis:** 6 de los 64 proyectos probados lo declaran en sus dependencias (`incubator`, `job-web-demo`, `microblog`, `PlayChess`,
  `rails-base-app` y `webauthn-with-devise`); varios funcionan sin él porque solo lo usan para tareas de fondo. En aplicaciones
  actuales es habitual para sesiones, caché y colas.
- **Opciones:**
  1. Añadir Redis como un servicio más del sandbox, con imagen fijada por su hash, cuando el proyecto lo declare; sin puertos
     publicados y vacío al empezar. No añade ninguna dependencia de Go. **Recomendada.**
  2. Dejarlo fuera del MVP y decirlo con claridad cuando el proyecto lo declare.
- **Mientras tanto:** no se añadió. Es un servicio que la especificación no contempla, así que lo decide el dueño.
- **Estado:** resuelto con D-23 (2026-12-25): el dueño aceptó la opción 1. Se usa Redis 7.2, la última versión con licencia abierta,
  porque la imagen va en el paquete del cliente.

## BL-018 — T-EJE-01.2 no admite que la receta diga cuál es la base de datos del compose

- **Abierto:** 2026-12-26. **Historia afectada:** HU-EJE-01.
- **Descripción:** desde `37bec13` la receta de un proyecto con compose propio anota también su servicio de base de datos (`db`,
  `postgresql`), que hace falta para cargar datos y restaurarla. La prueba `TestEJE01_2_WebServiceAndPort` compara el bloque entero con
  uno que solo tiene archivo, servicio web y puerto, y falla por el campo nuevo.
- **Análisis:** CA-EJE-01.2 pide que se identifiquen el servicio web y su puerto, y los dos salen bien (`web`, 80). El valor nuevo
  también es correcto: el compose de F-CMP tiene un servicio `db` con PostgreSQL. No se vio antes porque las pruebas con Docker no se
  habían repetido desde ese cambio.
- **Opciones:**
  1. Añadir a lo que espera la prueba la base de datos de F-CMP. Comprueba más que antes. **Recomendada.**
  2. Quitar el campo de la receta. Los proyectos con compose propio volverían a quedarse sin datos ni restauración.
- **Mientras tanto:** la prueba no se tocó. El resto de la suite no depende de ella.
- **Estado:** resuelto el 2026-12-28. El dueño autorizó la opción 1; las tres pruebas de HU-EJE-01 pasan con Docker.

## BL-019 — Dos pruebas fijan que el `.env` de un compose se escriba en la copia del proyecto

- **Abierto:** 2026-12-29. **Historias afectadas:** HU-EJE-01 y la comprobación de artefactos entre etapas.
- **Descripción:** el arreglo E-151 escribe en la copia aislada el `.env` que el compose nombra y que no viene en el repositorio. Las
  etapas siguientes comprueban que esa copia no haya cambiado, así que cuando el compose arranca bien la corrida se detiene antes de
  cargar los datos. Se vio con el mismo mecanismo en `Blog-app` («missing input artifact ingest/src»).
- **Análisis:** el archivo tiene que estar fuera de la copia, en la carpeta de trabajo, y el compose de Bunji apuntar a él con
  `env_file: !override`; comprobado con Docker Compose 5.7.1: el proyecto no se toca. `TestEJE01_1_EnvFileOfTheComposeIsWritten` y
  `TestEJE01_3_EnvFileOfAFailedComposeIsRemoved` son pruebas nuestras de E-151, no de la especificación, y la primera busca el archivo
  dentro de la copia.
- **Opciones:**
  1. Escribirlo en la carpeta de trabajo y que la primera prueba lo busque allí. **Recomendada.**
  2. Dejarlo como está: los proyectos cuyo compose arranque gracias a ese archivo se detienen antes de los datos.
- **Mientras tanto:** las pruebas no se tocaron. Afecta solo a proyectos con compose propio, sin su `.env`, y que arrancan con él.
- **Estado:** resuelto el 2026-12-29. El dueño autorizó la opción 1. Solo hubo que cambiar la primera prueba, que además comprueba
  ahora que la copia queda intacta; la segunda sigue igual.
