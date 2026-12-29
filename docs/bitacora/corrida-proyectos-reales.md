# Corrida con proyectos reales, con Claude como proveedor de LLM (2026-12-22)

Esta corrida no es H10. H10 pide la API key del dueño y un modelo real; aquí el proveedor del LLM fue **Claude respondiendo a mano**
cada petición, a través de un puente local compatible con OpenAI (`base_url: http://127.0.0.1:8099/v1`). Sirve para ver si el
producto funciona de punta a punta y para encontrar bugs; **no mide la calidad de un modelo**: las respuestas de extracción
las dio una persona (yo) leyendo el archivo, y las de archivos sin rutas ni campos se contestaron `{"facts":[]}` por regla.

El puente y el parche de red de las construcciones son de esta sesión y no se subieron al repositorio:
`BUNJI_TEST_BUILD_PROXY` y `BUNJI_TEST_BUILD_CA` (ya existían para pruebas) apuntaron a un reenviador TCP en la IP del puente de
Docker, porque el proxy de la sesión solo escucha en `127.0.0.1` y los contenedores de construcción no llegan a él.

## Resultados

| Proyecto | Pila | Etapas | Pantallas | Estados | Acciones | Campos | Reglas | Roles | Llamadas LLM |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| F-DEMO (CRM del repositorio) | Node, Express | 10 de 10 | 15 | 12 | 103 | 18 | 21 | 2 | 7 |
| `miguelgrinberg/microblog` | Python, Flask, PostgreSQL | 10 de 10 | 38 | 4 | 35 | 8 | 7 | 1 | 41 |
| `gothinkster/node-express-realworld-example-app` | TypeScript, Express, Prisma, PostgreSQL | 10 de 10 | 20 | 1 | 1 | 0 | 0 | 1 | 27 |
| `spring-projects/spring-petclinic` | Java, Spring Boot | falla en `execution` | | | | | | | 1 |

- **F-DEMO:** además se sirvió la réplica (`bunji-replica serve`) con un token y se le preguntó al agente «¿Cómo creo un cliente
  nuevo?». El agente pidió el contexto, yo respondí `kind: guide` con referencias, y la réplica devolvió el texto, las
  referencias y un paso calculado del grafo con sus localizadores (`link "Nuevo cliente"`).
- **microblog:** la construcción falló con Python 3.13 (greenlet, multidict y psycopg2-binary no compilan). El agente de
  reparación recibió el fallo, yo respondí `set_runtime_version python 3.11` y la construcción pasó.
- **realworld:** el sistema no arrancaba (faltaba `prisma generate` y la base de datos). El agente de reparación se invocó tres
  veces: añadir PostgreSQL, fijar `DATABASE_URL` y cambiar el comando de inicio. Con eso arrancó.
- **petclinic:** no se pudo construir **en esta sesión**: Gradle descarga su distribución por HTTPS y Java no confía en la CA del
  proxy de la sesión (`PKIX path building failed`). Es una limitación del entorno, no del producto; en una máquina con red normal
  no ocurre. Sí destapó el bug del compose de solo bases de datos (abajo).

## Bugs encontrados y arreglados

1. **`WaitReady` con el sandbox cerrado (HU-EJE-09).** Con aislamiento solo el gateway publica puerto, pero se esperaba el puerto
   publicado de cada componente: `bunji generate` agotaba el plazo. Ahora se prueba desde dentro de la red (`Compose.Probe`).
   Las tres pruebas I de EJE-09 pasaron por primera vez con Docker real y Railpack.
2. **Navegador de exploración en red cerrada.** Una red interna no publica el puerto de DevTools. Ahora el navegador arranca en
   `edge`, se conecta a `sandbox` y lleva un proxy inexistente salvo para direcciones privadas.
3. **Compose que solo trae bases de datos (HU-EJE-01).** El `docker-compose.yml` de petclinic solo tiene MySQL y PostgreSQL y se
   trató como el sistema: tres minutos esperando a que MySQL respondiera HTTP. Ahora un servicio que publica solo puertos de
   datos no cuenta como web y la cascada sigue con Railpack.
4. **El agente de reparación nunca se invocaba (HU-EJE-03).** El cableado no fijaba `MaxRepairs`, que quedó en 0; con un LLM
   configurado un fallo de construcción iba directo a la pregunta al dev. Ahora el límite es 3.
5. **Base de datos no detectada con Prisma (HU-ANA-01).** `schema.prisma` y `DATABASE_URL` de `.env.example` ahora muestran el
   motor.

## Observaciones sin arreglar

- **Prefijos de rutas.** La extracción es por archivo: un `Blueprint(..., url_prefix='/auth')` se declara en otro archivo, así que
  en microblog quedaron `/login` y también `/auth/login` (esta la encontró la exploración). Hace falta una pasada que una
  los prefijos de blueprint o de router.
- **Sin usuarios de prueba no hay exploración autenticada.** microblog y realworld corrieron sin `roles:` en `config.yml` y solo se
  exploró como anónimo: 4 estados y 1. Para un resultado útil el dev debe definir usuarios de prueba, o el producto debería
  poder sembrarlos.
- **APIs sin interfaz.** realworld solo expone JSON; la exploración con navegador casi no produce estados. Para ese tipo de proyecto
  haría falta modelar los endpoints.
- **`flows`, `components` e `integrations` salieron vacíos en las cuatro corridas.** No investigué si es lo esperado hasta H7.
- **Etapa `seed` de realworld:** no se ejecutó trabajo (4 ms) porque la base de datos se declaró con el agente de reparación y no
  como servicio de base de datos. Con el arreglo 5 el motor se detecta; no volví a correr este proyecto.
- **`bunji-sim` debe compilarse estático** (`CGO_ENABLED=0`): la imagen es Alpine y un binario dinámico falla con
  `exec ... no such file or directory`.
- **Docker Hub limita las descargas anónimas (429).** Afectó a `alpine:3.20` y `postgres:17-alpine`; se resolvió etiquetando
  localmente las imágenes que ya estaban en caché.

## Qué falta para tomarlo como validación

- Repetir con un modelo real (H10, BL-006) y con usuarios de prueba definidos.
- Un cuarto proyecto con login y datos (el «proyecto del dueño» que no tengo: usé F-DEMO).
- Construir petclinic en una máquina con red normal.

# Segunda corrida: el cerebro `.bto` con cinco proyectos de código abierto (2026-12-23)

Objetivo: comprobar que `bunji generate` escribe el cerebro (`brain/brain.bto`) y que todo el recorrido funciona con
proyectos reales. Igual que en la primera corrida, el LLM fue un puente local. Esta vez las extracciones y los
formularios los respondió un **bot con patrones por framework** (Flask, Express, Django, WTForms), no un modelo: es más
débil (por ejemplo, no lee rutas escritas en varias líneas). Las peticiones de reparación y de mapeo de columnas las
respondí yo, una por una, leyendo el registro como lo haría un modelo.

Cada proyecto llevó un usuario de prueba creado con un comando de `seed` en `config.yml`, como lo haría el dev
(Passport-Login guarda los usuarios en memoria y se exploró como anónimo).

| Proyecto | Pila | Etapas | Reparaciones del agente | Login | Cerebro |
| --- | --- | --- | --- | --- | --- |
| `WebDevSimplified/Nodejs-Passport-Login` | Express, EJS | 11/11 | Node 12 (bcrypt de 2019), Python 3.10 para node-gyp, comando de inicio y `SESSION_SECRET` | anónimo | 3 pantallas, 5 campos con reglas, guardas, permisos y guía `/login → /register` |
| `miguelgrinberg/microblog` | Flask, PostgreSQL | 11/11 | Python 3.11 | ok (tras 2 arreglos) | 26 rutas; casi todo oculto por BL-007 |
| `gothinkster/node-express-realworld-example-app` | Express, Prisma, PostgreSQL | 11/11 | `DATABASE_URL`, `prisma generate` en la construcción | API sin login | 4 rutas; datos sintéticos en 7 tablas (tras 1 arreglo) |
| `miguelgrinberg/flasky` | Flask, SQLite | 11/11 | Python 3.9, instalación propia, `SERVER_NAME`, inicio con `flask deploy` | ok (tras 1 arreglo) | 43 rutas; casi todo oculto por BL-007 |
| `mdn/django-locallibrary-tutorial` | Django, SQLite | 11/11 | ninguna | falla: BL-008 | 14 rutas del código, nada explorado |

F-DEMO se volvió a generar con la caché: solo corrió la etapa nueva y su cerebro tiene guía, permisos por rol
(`staff` denegado en `/admin/usuarios`), guardas, `server.js:105` y el texto de inyección marcado.

## Bugs del producto encontrados y arreglados

1. **El formulario de login no se encontraba (HU-EXP-01).** Chrome entrega los elementos en el orden del árbol de
   accesibilidad, no del documento; en microblog el botón «Sign In» venía antes de los campos. Ahora se busca por
   formulario, conservando el orden del documento cuando existe.
2. **Un login correcto se tomaba como rechazado (HU-EXP-01).** Cualquier petición fallida de la página de destino lo
   anulaba, y en el sandbox sin Internet todo recurso de CDN falla. La especificación no pide eso; ahora basta con que
   la página responda y ya no pida contraseña.
3. **Portada pública con el login en otra ruta (HU-EXP-01).** flasky muestra «Hello, Stranger!» en `/` y su formulario
   está en `/auth/login`; Bunji solo probaba `/login`. Ahora sigue el enlace de login de la portada («Log In»,
   «Iniciar sesión»…) y el re-login reutiliza esa ruta.
4. **Campos únicos de PostgreSQL ignorados (HU-DAT-03).** Prisma declara los únicos como índices, no como
   restricciones; los datos sintéticos repitieron un nombre de etiqueta y la corrida se detuvo. Ahora se leen los
   índices únicos (`pg_index`).
5. **Avisos de Compose leídos como servicios (HU-EJE-01).** El aviso de `version` obsoleto de flasky creó un archivo de
   log por palabra, y `Exited` podía reportar esas palabras como contenedores detenidos.

Cada arreglo tiene una prueba que falla sin él. La suite completa (`go test ./...`), `go vet` y `golangci-lint` con y
sin tags quedaron sin incidencias.

## Hallazgos que no arreglé

- **BL-007:** con recursos de CDN, la revisión oculta casi toda la app (ver `bloqueos.md`).
- **BL-008:** Django con `ALLOWED_HOSTS` fijo responde 400 al navegador (ver `bloqueos.md`).
- **Mapeo de columnas de tablas internas:** la etapa de datos pregunta al LLM por las columnas de `_prisma_migrations`
  aunque luego salta la tabla (ya tiene filas). Es una pregunta de más, no un error.
- **`DATABASE_URL` solo si el proyecto la declara** en `.env.example`; realworld no la declara y necesitó la
  reparación.
- **Prefijos de rutas** (blueprints de Flask, `/api` de Express): siguen perdiéndose entre archivos.
- **Entorno de la sesión, no del producto:** el proxy cambió de puerto al reiniciarse el contenedor y la construcción
  quedó colgada hasta relanzar el reenviador; `mise` no pudo verificar Python 3.8 (403 de la API de GitHub de la
  sesión) y se usó 3.9; Docker Hub limita las descargas anónimas.

Los cerebros de estas corridas están en `docs/cerebros/corridas/`.

# Tercera corrida: D-17 (hosts externos aparte) con microblog y flasky (2026-12-23)

El dueño resolvió BL-007 con la opción (1): las peticiones fallidas a hosts públicos de Internet no dejan una pantalla
«con errores»; se registran en `external` de la ruta y en el cerebro (`external_unavailable`). Ver D-17.

## Bug encontrado al repetir: IP fija de los simuladores (HU-EJE-09)

La primera repetición de microblog falló con `Address already in use`: el contenedor de simuladores tiene una IP fija
(`.2`) en la red cerrada y Docker reparte las demás IP de la misma subred; si la base de datos arranca antes, puede
quedarse con la `.2`. Antes funcionaba por el orden de arranque. Ahora la red declara un `ip_range` en la mitad alta de
la subred y la IP fija nunca se reparte. Prueba: `TestEJE09_SimulatorsAddressIsOutsideTheDynamicRange` (falla sin el
arreglo).

## microblog

| | Antes de D-17 | Después |
| --- | --- | --- |
| Estados publicados | 1 | 12 |
| Campos publicados | 0 | 13 |
| Transiciones publicadas | 0 | 45 |
| Rutas «con errores» | todas las exploradas | `/export_posts` (falla real dentro del sandbox) |
| Hosts externos registrados | — | `cdn.jsdelivr.net`, `cdnjs.cloudflare.com`, `www.gravatar.com` |

El cerebro ya responde con guía («Pulsa «Profile»», «Pulsa «Edit your profile»») y explica `/edit_profile` con sus
campos, reglas (`about_me` máximo 140) y la guarda `login_required`.

## flasky

| | Antes de D-17 | Después |
| --- | --- | --- |
| Estados publicados | 0 (de 10) | 10 |
| Campos publicados | 0 (de 16) | 16 |
| Transiciones publicadas | 0 (de 68) | 68 |
| Rutas «con errores» | 24 ocultas | ninguna |
| Hosts externos registrados | — | `cdnjs.cloudflare.com`, `secure.gravatar.com` |

El cerebro guía hasta «Change Password» y explica sus tres campos obligatorios. Los cerebros de `docs/cerebros/corridas/`
de microblog y flasky son los de esta corrida.

# Cuarta corrida: D-18 (el navegador entra por el gateway) con Django (2026-12-23)

El dueño resolvió BL-008 eligiendo que el navegador entre por el gateway. Antes de tocar el producto se probó a mano:
Chromium en la red `edge` con `--proxy-server=http://gateway:80` y `--proxy-bypass-list=<-loopback>;…`, abriendo
`http://127.0.0.1:<puerto>`, recibió 200 de Django donde antes había 400. Se descartó reescribir `Host` a un valor fijo
en Caddy: las URL absolutas que construyen Laravel o Rails apuntarían a `127.0.0.1` dentro del contenedor del
navegador y se romperían. Con el gateway como proxy, el navegador abre la misma dirección que el chequeo de salud y la
réplica, y esas URL vuelven a pasar por el gateway.

| `mdn/django-locallibrary-tutorial` | Antes de D-18 | Después |
| --- | --- | --- |
| Login | 400 DisallowedHost | ok, aterriza en `/catalog/` |
| Estados | 0 | 40 |
| Campos | 0 | 50 (44 reglas) |
| Transiciones | 0 | 540 |
| Rutas «con errores» | — | ninguna |
| Hosts externos registrados | — | `cdn.jsdelivr.net` |

El cerebro guía hasta «Create author» y explica su formulario (nombre y apellido obligatorios, máximo 100).

Con D-17 y D-18, los cinco proyectos de código abierto completan las 11 etapas con su cerebro.

# Quinta corrida: comprobación de D-18 sin regresiones (2026-12-23)

D-18 cambia cómo llega el navegador a cualquier sistema en un sandbox cerrado, así que se repitieron desde cero
(`--force`) los otros cinco proyectos, con las mismas respuestas de reparación de las corridas anteriores.

| Proyecto | Estado | Resultado frente a la corrida anterior |
| --- | --- | --- |
| Nodejs-Passport-Login | ok, 11/11 | mismo cerebro, byte a byte |
| microblog | ok, 11/11 | mismo cerebro; 12 estados y 45 transiciones publicados |
| realworld | ok, 11/11 | mismo cerebro; datos sintéticos en 7 tablas |
| flasky | ok, 11/11 | mismo cerebro; 10 estados y 68 transiciones publicados |
| F-DEMO | ok, 11/11 | mismo cerebro; 2 roles, 12 estados, inyección registrada como dato |

Los cinco cerebros reconstruidos son idénticos a los guardados en `docs/cerebros/corridas/`: D-18 no cambió nada en
ellos y el recorrido completo es reproducible. Con django-locallibrary (cuarta corrida), los seis proyectos completan
las 11 etapas con D-17 y D-18.

# Sexta corrida: sintaxis de parámetros de ruta (2026-12-23)

`analysis.RoutePattern` solo reconocía `{x}`. Las rutas `:id` (Express), `<int:id>` y `<username>` (Flask, Django),
`[id]` (Next.js) y `*path` (Rails) quedaban literales: el modelo duplicaba la pantalla y la exploración visitaba
`/clientes/:id` tal cual, recibía 404 y la reportaba inaccesible. Ahora todas pasan a `{id}`.

| Proyecto | Rutas en la exploración | Inaccesibles | Pendientes | Publicado |
| --- | --- | --- | --- | --- |
| F-DEMO | 10 → 8 | 3 → 1 (`/`, que solo redirige) | 3 → 1 | igual (12 estados, 18 campos) |
| flasky | 43 → 24 | 31 → 12 | — | igual (10 estados, 16 campos) |

Las 12 inaccesibles que quedan en flasky son prefijos de blueprint perdidos entre archivos (`/login` frente a
`/auth/login`), un límite del bot de extracción de estas pruebas, no de la sintaxis. No se emparejan rutas con texto
libre (`/user/<username>` con `/user/ana`): sería una heurística que podría fusionar dos pantallas distintas.

# Séptima corrida: 20 proyectos frente a un inventario independiente (2026-12-23 y 24)

20 proyectos públicos de Flask, Django, Laravel, Rails, Express y Go. De cada uno se hizo aparte un inventario leyendo su
código (páginas, campos, reglas, permisos), sin usar Bunji, y se comparó con el cerebro generado. Inventarios y comparador:
`docs/cerebros/herramientas/inventarios/` y `comparar.py`. Cifras completas: `pruebas/corrida-20-proyectos.json`.

**Resultado:** 19 de 20 completan las 11 etapas. `laragigs` no se puede construir (BL-009).

| Proyecto | Tecnología | Páginas | Visitadas | Nombres de campos | Campos en su página | Reglas | Permisos | Ayuda |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| bluelog | Flask | 94 % | 94 % | 87 % | 83 % | 67 % | 100 % | sí |
| albumy | Flask | 88 % | 70 % | 86 % | 59 % | 56 % | 100 % | sí |
| microblog | Flask | 83 % | 75 % | 94 % | 75 % | 88 % | 100 % | sí |
| flasky | Flask | 88 % | 75 % | 93 % | 68 % | 42 % | 83 % | sí |
| sayhello | Flask | 100 % | 100 % | 100 % | 100 % | 100 % | — | sí |
| django-ecommerce | Django | 86 % | 64 % | 54 % | 43 % | 53 % | 71 % | sí |
| django-locallibrary-tutorial | Django | 89 % | 89 % | 98 % | 93 % | 85 % | 100 % | no |
| django-beginners-guide | Django | 94 % | 88 % | 100 % | 89 % | 67 % | 43 % | sí |
| simple-django-login-and-register | Django | 93 % | 86 % | 100 % | 90 % | 65 % | 100 % | sí |
| pingcrm | Laravel + Vue | 100 % | 100 % | 82 % | 82 % | 53 % | 100 % | sí |
| sample_app_6th_ed | Rails | 87 % | 87 % | 100 % | 70 % | 21 % | 0 % | receta |
| hackathon-starter | Express | 98 % | 71 % | 88 % | 59 % | 67 % | 100 % | no |
| node-express-mongoose-demo | Express + MongoDB | 100 % | 100 % | 100 % | 100 % | 38 % | 100 % | no |
| Mybrary | Express + MongoDB | 78 % | 78 % | 100 % | 67 % | 100 % | — | no |
| Nodejs-Passport-Login | Express | 100 % | 67 % | 100 % | 100 % | 100 % | 100 % | sí |
| node_passport_login | Express + MongoDB | 100 % | 25 % | 67 % | 33 % | 100 % | 0 % | no |
| storybooks | Express + MongoDB | 50 % | 12 % | 0 % | 0 % | — | 100 % | no |
| node-express-realworld-example-app | Express + Prisma (API) | 50 % | 38 % | — | — | — | 100 % | no |
| golang-gin-realworld-example-app | Go/Gin (API) | 0 % | 0 % | — | — | — | — | sí |

Cada cifra es la parte del inventario que aparece en el cerebro. «Ayuda»: `sí`, el agente de reparación necesitó una respuesta,
que se dio a mano; `receta`, la receta se escribió a mano; `no`, se construyó y arrancó solo.

Media de los 17 proyectos con interfaz (sin peso por tamaño, y sin los que no tienen el dato): páginas 90 %, visitadas 75 %,
nombres de campos 85 %, campos en su página 71 %, reglas 69 %, permisos 80 %.

## Cómo leer estas cifras

- **El LLM es simulado.** Un bot de patrones extrae los hechos y las reparaciones las escribió una persona o la sesión: no miden
  un modelo real (BL-006). 11 proyectos necesitaron una reparación y 1 una receta escrita a mano.
- **Los proyectos se prepararon.** Los usuarios de prueba y, en 14 de ellos, los comandos de datos se escribieron en su
  `config.yml`.
- **Los arreglos salieron de estos mismos proyectos.** Es de esperar que un proyecto nuevo dé cifras más bajas; para medirlo
  hace falta un grupo que no se haya usado para corregir.
- **El inventario también puede fallar.** Lo hicieron agentes que leyeron el código; no se revisó campo por campo.
- **«Reglas» no cuenta `required`**, que se mide aparte (`required_ok`), ni las notas de texto libre del inventario.
- Algunos inventarios tienen muy pocas reglas: el 100 % de Mybrary, sayhello o node_passport_login pesa poco.
- Todos corrieron con el mismo binario, salvo `microblog`, que se repitió con uno posterior que solo
  añade la columna JSON.

## Lo que falta

| Hueco | Dónde se ve |
| --- | --- |
| Entrar con Google u otro proveedor | storybooks |
| Base de datos fija en el código | node_passport_login |
| Páginas con enlace de un solo uso (restablecer contraseña) | casi todos |
| Pantallas de administrador, sin un usuario con ese rol en la configuración | albumy, flasky |
| Página con error de JavaScript al cargar | `/checkout` de django-ecommerce |
| Permisos y rutas de Rails (no hay introspección) | sample_app_6th_ed |
| APIs sin interfaz | golang-gin, realworld |
| Reglas que no se deducen de un mensaje (`equalTo`, formato) | Flask, Rails |
| El panel `/admin` de Django gasta el tope de 200 estados | django-locallibrary |

# Octava corrida: los huecos corregidos y cinco proyectos no vistos (2026-12-24)

Dos mediciones que no se deben mezclar. En la primera, Bunji se corrigió con los mismos proyectos que se miden. En la segunda, los
proyectos los eligió e inventarió otro agente, y Bunji quedó congelado (commit `82ea614`) antes de verlos.
Cifras completas: `pruebas/corrida-proyectos-nuevos.json`.

## Los 19 conocidos, con los huecos de la séptima corrida corregidos

Todos completan las etapas. Media de los 17 con interfaz (misma cuenta que en la séptima corrida; los cerebros de antes, puntuados con
el comparador actual, dan las mismas medias de antes):

| Qué | Séptima corrida | Ahora |
| --- | --- | --- |
| Páginas encontradas | 90 % | 100 % |
| Páginas visitadas | 75 % | 86 % |
| Nombres de campos | 85 % | 97 % |
| Campos en su página | 71 % | 92 % |
| Reglas | 69 % | 93 % |
| Permisos | 80 % | 97 % |

Los más flojos: reglas de `django-ecommerce` (58 %) y `hackathon-starter` (67 %), y permisos de las APIs (`golang-gin` 0 %,
`realworld` 50 %).

## Cinco proyectos nuevos, a ciegas

Con Bunji congelado y como mucho 3 reparaciones, respondidas solo con el error a la vista: **1 de 5 terminó, y con una ayuda**.

| Proyecto | Tecnología | Resultado a ciegas | Causa |
| --- | --- | --- | --- |
| Blog_mini | Flask 0.10 | no arrancó | código de Python 2 |
| inventory-management-system | Laravel 12 | no arrancó | faltaba el driver de PostgreSQL; la causa no llegaba al registro |
| bestbags-nodejs-ecommerce | Express + MongoDB | dado por caído | su portada falla sin datos, y los datos se cargan después |
| OnlineShop | Spring Boot 2.3 | no se construyó | `pom.xml` nombra el compilador del PC del autor |
| student-management-using-django | Django | terminó, con `migrate` añadido a mano a su configuración | páginas 100 %, visitadas 15 %, nombres de campos 89 %, reglas 65 %, permisos 7 % |

Lo que falla con un proyecto desconocido es **construir y arrancar**, no analizar.

## Los mismos cinco, después de corregir

Ya no es una medición a ciegas: dice que los arreglos funcionan, no cuánto acertará Bunji con otro proyecto.

| Proyecto | Páginas | Visitadas | Nombres de campos | Campos en su página | Reglas | Permisos | Ayuda |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OnlineShop | 100 % | 93 % | 100 % | 97 % | 57 % | 95 % | no |
| bestbags-nodejs-ecommerce | 100 % | 87 % | 92 % | 92 % | 75 % | 67 % | comandos de datos de su README en `config.yml` |
| inventory-management-system | 96 % | 67 % | 85 % | 62 % | 44 % | 100 % | no |
| student-management-using-django | 100 % | 65 % | 89 % | 79 % | 65 % | 63 % | no |
| Blog_mini | — | — | — | — | — | — | no se puede construir; el mensaje lo explica |

`laragigs`, bloqueado en la séptima corrida (BL-009), también termina sin ayuda: 100 % de páginas, campos y permisos, 89 % de reglas.
`pingcrm` da las mismas cifras con 1 reparación en vez de 4. Se repitieron F-DEMO, flasky, storybooks, Mybrary y
simple-django-login-and-register, sin cambios a peor.

Los arreglos están en `analysis.md`, `execution.md`, `explore.md` y `seed.md`, en la sección del 2026-12-24.

## F-LAR y F-RS de punta a punta

Las primeras corridas completas de los dos fixtures de cierre en esta sesión. No es la prueba final de H10, que pide un LLM real.

- **F-LAR:** entra con `admin` y `staff`, 9 estados y 6 campos; `/users` queda permitida a `admin` y negada a `staff`.
- **F-RS:** entra con los dos usuarios en la SPA, 3 estados y 5 campos.
- Construir F-LAR descubrió un fallo de los arreglos de PHP (un proyecto sin Node no se construía), ya corregido.

## Cómo leer estas cifras

- **El LLM sigue siendo simulado** (BL-006): un bot de patrones extrae y las reparaciones se responden a mano.
- **Las opciones de un `select`** están en el cerebro con el texto visible; el inventario apunta el valor interno y el comparador las
  cuenta como regla que falta.
- `inventory-management-system` gasta los 20 minutos de exploración: tiene formularios grandes y una página que se bloquea.
- Tras la última corrida de los conocidos cambiaron las reglas de Spring, la espera de los backends y la construcción de PHP sin Node.
  Se probaron con OnlineShop, F-LAR y F-RS, no con los 19.

## Lo que falta

| Hueco | Dónde se ve |
| --- | --- |
| Datos de prueba para MongoDB | bestbags |
| Permisos en Gin | golang-gin |
| Reglas escritas a mano en un controlador (`equalTo`, `unique`) en Java | OnlineShop |
| Opciones de los grupos de `radio` y `checkbox` | OnlineShop |
| Una API abierta por su dirección no lleva el token de la SPA y sale negada para todos | F-RS |
| Python 2 | Blog_mini |
| Una medición a ciegas con otro grupo, para saber cuánto mejoró | — |

# Novena corrida: segunda medición a ciegas, sondeo y despliegue real (2026-12-24)

## Segunda medición a ciegas

Cinco proyectos elegidos e inventariados por otro agente, con Bunji congelado en `ab642b2`. **Dieron un resultado útil 1 de 5.**

| Proyecto | A ciegas | Causa |
| --- | --- | --- |
| CMMS (Express, MongoDB) | completo sin ayuda; páginas, campos y permisos al 100 %, le falta su única regla | — |
| My-Blog-layui (Spring) | terminó vacío | la base se carga de un `.sql`; el panel pide un captcha |
| urlhub (Laravel) | no se construyó | extensiones y parches de Composer |
| Django-WebApp | no se detectó | sin lista de dependencias |
| job-web-demo (Flask) | no arrancó en 5 reparaciones | dirección de MySQL en el código, sin migraciones |

Después de corregir, ya sin ser a ciegas y sin ayuda en ninguno:

| Proyecto | Páginas | Visitadas | Nombres de campos | Reglas | Permisos |
| --- | --- | --- | --- | --- | --- |
| Django-WebApp | 100 % | 79 % | 100 % | 93 % | 100 % |
| job-web-demo | 100 % | 100 % | 100 % | 75 % | 100 % |
| urlhub | 100 % | 88 % | 100 % | 83 % | 100 % |
| My-Blog-layui | 91 % | 32 % | 7 % | — | 0 % |

My-Blog queda limitado por su captcha, que Bunji nombra en el error de login.

## Sondeo: construir y arrancar 20 proyectos nuevos

Sin LLM, sin configuración y sin explorar. **Arrancaron 6 de 20 y 4 mostraron su página de inicio.** Causas por número de proyectos (uno puede tener
varias): carpetas que no son la aplicación (4), versión del lenguaje (4), base de datos escrita en el código (4), `classmap` de Laravel (2), `mvnw`
antiguo (2), valores de muestra o variables que faltan (2) y ocho más, una vez cada una. Los números sirven para ordenar el trabajo, no como tasas.

## Primeros despliegues de proyectos reales

Generar, empaquetar, desplegar y entrar con un navegador, dos visitantes a la vez. Hasta este día ninguna ejecución normal se podía empaquetar.

| Proyecto | Datos | Entra identificado | Enlaces internos rotos | Páginas abiertas con error |
| --- | --- | --- | --- | --- |
| f-lar (Laravel) | MySQL | sí | 0 | 0 |
| Mybrary (Express) | MongoDB | no tiene login | 0 | 0 de 8 |
| job-web-demo (Flask) | MySQL | sí | 0 | 0 de 8 |
| Django-WebApp | SQLite | sí | 0 | 1 de 8: una imagen que no está en su repositorio |
| CMMS (Express) | MongoDB | sí | 0 | 0 |

Los fallos que destapó están en `pack.md`, `replica.md` y `explore.md`. No se probó el asistente en estos despliegues.

## El mismo sondeo, después de corregir

Los mismos 20 proyectos, sin LLM ni configuración: **arrancan 19 (antes 6) y 18 abren una página al entrar (antes 4)**. E-BookShop no compila por errores
de su autor, y DJANGO-PROJECT no tiene página en `/`. Se corrigió mirando estos proyectos, así que no dice cuánto acertará Bunji con otros.

# Décima corrida: tercera medición a ciegas (2026-12-24)

Diez proyectos elegidos e inventariados por otro agente, con Bunji congelado en `2f07c0d` y **sin ninguna ayuda**: a cada petición de reparación no se
le dio una respuesta útil. **Terminó 1 de 10, y casi vacío.**

| Proyecto | A ciegas | Causa |
| --- | --- | --- |
| warehouse (PHP) | terminó con el 8 % de las páginas | `SHOW TABLES FROM` con el nombre de base del autor; `logout.php` y enlaces con `?id=` |
| simple-node-blog (Express, MySQL) | no arrancó | se cae sin sus tablas, que están en un `.sql` |
| placement-cell (Express, MongoDB) | no arrancó | variables de ejemplo en un JSON; dirección de MongoDB de muestra |
| hotel-django | no arrancó | paquete que nadie declara |
| PlayChess (Flask) | no se construyó | versiones de 2019, una publicada de nuevo después |
| ordering (Laravel) | no arrancó | comentario junto a `DB_CONNECTION` |
| super-blog (Laravel 5) | no se construyó | Node actual para `node-sass` |
| rails-base-app | no arrancó | detectado como Vite; falta `git` |
| spring-realworld | no se construyó | el envoltorio de Maven no descarga (probablemente la red de la sesión) y varios módulos |
| Django_BlogApp | no se construyó | red de la sesión: GitHub responde 403 al verificar Python 3.10.6. No mide a Bunji |

Fallo del arnés: mi script respondía a una petición vieja, y los nueve acabaron por tiempo agotado del LLM. Los nueve habían fallado ya en su primer
intento, así que el veredicto no cambia. También estaba mal el comando de datos que el arnés daba a hotel-django.

# Undécima corrida: cuarta medición a ciegas (2026-12-25)

Diez proyectos que Bunji nunca había visto, elegidos al azar por un agente, que escribió aparte el inventario de cada uno. Bunji quedó
congelado en `9dfc6a1`, sin ninguna respuesta a las reparaciones. El LLM es simulado: esto mide a Bunji, no a un modelo real.

**A ciegas terminan 5 de 10** (en la tercera medición, 1 de 10).

| Proyecto | Tecnología | Resultado | Páginas halladas / visitadas | Nombres de campos | Reglas | Permisos |
| --- | --- | --- | --- | --- | --- | --- |
| SafeZone | Laravel 12 | termina | 100 / 92 % | 100 % | 56 % | 100 % |
| crud_application | Laravel 5.3 (2017) | no se construye | — | — | — | — |
| E-Shop-Using-PHP | PHP sin framework | termina, sin login | 82 / 82 % | 63 % | 30 % | — |
| RecipeGeneratorWeb | Django | termina | 100 / 93 % | 100 % | 89 % | 100 % |
| tech-blog | Django, PostgreSQL | no se construye | — | — | — | — |
| flask-blog | Flask | no arranca | — | — | — | — |
| MongoDB-Chat-App | Express, MongoDB | termina | 100 / 50 % | 100 % | 0 % | — |
| wde-online-shop | Express, MySQL | no arranca | — | — | — | — |
| fredbet | Spring Boot | termina | 98 / 88 % | 82 % | 52 % | 100 % |
| todo-rails-angular | Rails 4.1 (2014) | no se construye | — | — | — | — |

## Causas y arreglos generales

**Construir y arrancar (HU-EJE-02, HU-EJE-06)**
- Un `requirements.txt` en UTF-16, el que escribe PowerShell, se lee como los demás (`analysis.DecodeText`).
- Paquetes de Python fijados a una versión sin archivos compilados para 3.9: se usa la primera que los tiene. La tabla sale de PyPI.
- Un paquete que falta se elige junto con los demás; solo, cambiaba la versión de Django.
- Los módulos nativos de los estilos de un proyecto PHP o Ruby que ningún Node compila no detienen la construcción.
- MySQL 5.7 para las aplicaciones que piden un modo que MySQL 8 quitó, y clientes antiguos de MySQL que trae otro paquete.
- Bundler para un Ruby que no lo trae, y la imagen oficial de Ruby 2.3 para Rails anterior a Ruby 2.4.
- El secreto de las sesiones de Node se genera aunque ningún ejemplo lo nombre.

**Datos (HU-DAT-01, HU-DAT-03, HU-DAT-04)**
- La tabla que crea el almacén de sesiones no impide cargar los `.sql` del proyecto.
- Los datos generados no ocultan el sistema: nada queda en mantenimiento, bloqueado ni borrado, y casi todo queda publicado.
- Una aplicación sin mecanismo para crear usuarios recibe los de prueba en filas generadas, con la contraseña cifrada por su propia librería.

**Exploración (HU-EXP-01, HU-EXP-03)**
- Una página de registro no se toma por el login, aunque se llame «Sign in». La entrada de un panel se prueba como login.
- Un botón que solo abre otra página se sigue como un enlace.
- Las opciones cerradas de una lista y los tipos de archivo admitidos son reglas.

**Reglas del código (HU-ANA-03)**
- Se leen las comprobaciones escritas a mano en PHP sin framework (`analysis/phpcheck`) y en las vistas de Flask y Django
  (`adapters/introspection/python_checks.py`).
- Un formulario que envía a `/chats` recibe las reglas del modelo `Chat`. Las constantes de Java se sustituyen por su valor.

# Duodécima corrida: repetición de los conocidos (2026-12-25)

44 proyectos sin ayuda, para saber si algo empeoró. Se hizo en dos partes porque la primera se detuvo por un error del guion, y
las versiones de Bunji cambiaron entre ellas. No es una medición a ciegas: son proyectos ya usados para corregir.

- **Los 10 de la cuarta medición terminan sin ayuda.** `crud_application` llega al 100 % de páginas y campos desde que se siguen los
  enlaces del correo; `SafeZone`, al 100 % de páginas y campos y 90 % de reglas.
- **De los 37 de la segunda parte, 32 sin bajadas** y 6 con alguna subida: `OnlineShop` 71 → 93 % de reglas, `bestbags` 75 → 100 %,
  `inventory-management-system` 44 → 55 %, `hackathon-starter` 67 → 73 %, `simple-node-blog` 0 → 33 % y `super-blog` 31 → 94 % de páginas.
- **Los otros cinco:**

| Proyecto | Qué pasó | Causa | Ahora |
| --- | --- | --- | --- |
| pingcrm | no arrancó | su `Procfile` usa un servidor que solo pone Heroku; antes se le daba la respuesta a mano | termina, 100 % de páginas |
| placement-cell | se detuvo | la restauración de MongoDB falló una vez | termina, 100 % de páginas y campos |
| urlhub | se detuvo | el navegador murió; además, cada dato de la raíz era una pantalla | termina en 18 min, 88 % de páginas y 84 % de reglas |
| hotel-django | 97 → 78 % de páginas | un formulario por fila agotó el tiempo | termina en 13 min, 92 % de páginas y 98 % de reglas |
| super-blog | 86 → 59 % de reglas | no es una bajada: ahora se ven campos que antes no contaban | — |

**De qué está hecho lo que falta para guiar.** De 641 páginas de los 35 proyectos con interfaz y corrida completa, 456 (71 %) tienen un camino publicado.
De las 185 restantes, 96 no se visitaron, 54 se abrieron sin que ningún enlace llevara a ellas (muchas son el final de un trámite, como
«contraseña cambiada»), 27 están ocultas por un error y 8 dependen de otra sin camino.

# Decimotercera corrida: quinta medición a ciegas (2026-12-25)

Diez proyectos que Bunji no había visto, elegidos e inventariados por un agente aparte, con la versión congelada `6f7edf7` y sin
ninguna ayuda. **Terminan 6 de 10 y 4 dan un resultado útil. No se alcanza la meta (9 de 10) ni se mejora la ronda anterior (5 de
10).** Los grupos son pequeños y distintos, así que cuatro frente a cinco tampoco demuestra un empeoramiento.

| Proyecto | Tecnología | A ciegas | Páginas visitadas | Campos | Reglas | Con camino |
| --- | --- | --- | --- | --- | --- | --- |
| The-Story-Vault | Django | útil; solo entra el administrador | 94 % | 100 % | 75 % | 11/16 |
| voting-app-node | Express, MongoDB | útil | 86 % | 100 % | 29 % | 12/14 |
| crud-springboot-thymeleaf | Spring Boot | útil | 92 % | 74 % | 67 % | 8/13 |
| Family-Vault | Express, MySQL | útil; el login del proyecto no funciona: su página no tiene campo de contraseña | 80 % | 100 % | 17 % | 2/5 |
| simple-e-commerce | PHP, MySQL | termina, pobre: no encuentra el login | 29 % | 100 % | 50 % | 2/7 |
| build-an-ecommerce (Laravel 4.0) | Laravel, 2013 | no termina: pide la extensión Mcrypt | — | — | — | — |
| myStay | Laravel 8 | no se construye | — | — | — | — |
| incubator | Django 6 | no arranca | — | — | — | — |
| webauthn-with-devise | Rails 6.1 | no se construye | — | — | — | — |
| Martoquinz_Bank_web | Flask | se detiene al armar el modelo | — | — | — | — |

## Causas y arreglos generales

| Causa | Principio | Arreglo |
| --- | --- | --- |
| Un archivo de más de 32 KB se enviaba recortado al modelo, y su evidencia se comprobaba entera: la corrida se detenía | lo que se afirma y lo que se comprueba deben ser lo mismo | se lee entero, por partes (HU-ANA-05) |
| Un paquete de Node hacía una pregunta al instalarse | en una construcción nadie contesta | se instala sin los guiones de los paquetes, en un sistema que solo usa Node para sus estilos |
| `gunicorn` estaba en un grupo de paquetes opcional | declarado no es instalado | los grupos opcionales no cuentan |
| Rails sin `config/database.yml`, que toma la dirección de `DATABASE_URL` | la construcción necesita el mismo entorno que el arranque | se le da una dirección que nadie usa |
| El login estaba en un menú cerrado | un menú cerrado es parte de la página | se abren los menús de la portada para buscarlo |
| Un proyecto de Django con su propio modelo de usuarios | manda cómo entra el proyecto, no su framework | el usuario se crea también en ese modelo |

El fallo de los archivos largos habría detenido cualquier aplicación mediana. Los proyectos usados hasta ahora eran pequeños y no
lo mostraban: conviene incluir proyectos más grandes en las próximas rondas.

## Los mismos, después de corregir (ya no es a ciegas)

| Proyecto | A ciegas | Ahora | Páginas visitadas | Nombres de campos | Reglas | Con camino |
| --- | --- | --- | --- | --- | --- | --- |
| Martoquinz_Bank_web | se detenía | termina | 94 % | 88 % | 82 % | 46/49 |
| myStay | no se construía | termina, entran sus tres roles | 89 % | 95 % | 84 % | 27/35 |
| simple-e-commerce | 29 % de páginas | termina con login | 100 % | 100 % | 50 % | 4/7 |
| The-Story-Vault | un usuario de dos | entran los dos | 94 % | 100 % | 75 % | 15/16 |
| webauthn-with-devise | no se construía | termina; el usuario de prueba no entra | 62 % | 93 % | 75 % | 6/8 |
| incubator | no arrancaba | arranca, pero sin Redis casi todo falla | 5 % | 96 % | 86 % | 2/41 |
| build-an-ecommerce (Laravel 4.0, 2013) | no termina | sin tocar | — | — | — | — |

Dos causas más, que solo se vieron al llegar más lejos:

- **El usuario de prueba no tenía nada suyo.** Sin una cuenta, un pedido o un mensaje, sus páginas salen vacías y sin formularios. Ahora es
  dueño de algunas filas de cada tabla generada (`synth.Own`).
- **Los registros estaban en estados imposibles.** Una columna `status` de texto libre se llenaba con palabras al azar, y el código solo
  muestra `"ACTIVE"`. Ahora toma las palabras del propio código (`statesOf`). En `Martoquinz_Bank_web` los campos pasaron de 61 a 88 %; lo
  primero, sin lo segundo, no cambió nada.

# Decimocuarta corrida: repetición de los conocidos (2026-12-25)

42 proyectos con los arreglos de la quinta ronda. 39 terminan. `tech-blog`, `ordering` y `rails-base-app` se
detuvieron por falta de disco en la máquina de pruebas, no por Bunji, y se repiten. De los 39, 34 quedan igual y cinco
cambian:

| Proyecto | Cambio | Causa de lo que baja |
| --- | --- | --- |
| warehouse | páginas visitadas 96 → 100 % | |
| django-ecommerce | reglas 58 → 63 % | |
| E-Shop-Using-PHP | campos 79 → 89 %, permisos 100 → 67 % | encuentra una página más, `/orderform.php`, y le falta su permiso |
| inventory-management-system | páginas 67 → 74 %, reglas 55 → 48 % | ve más formularios, cuyas reglas no se asociaban a su pantalla |
| super-blog | páginas 94 → 100 %, reglas 59 → 55 % | ve la página de cambio de contraseña, con reglas que le faltan |

`inventory-management-system` ya no agota el tiempo de exploración. Revisar las bajadas descubrió dos afirmaciones
falsas y cuatro supuestos, que están en `metodo-de-evaluacion.md`.

# Decimoquinta corrida: sexta medición a ciegas (2026-12-25)

10 proyectos de 2025 y 2026 que Bunji no había visto, con 280 páginas en total, y la versión congelada `87eb6d0`. Se
eligieron y se inventariaron aparte, antes de medir. **Terminan 5 de 10, y solo uno da un resultado útil.** La quinta
ronda dio 4 de 10; estos son más grandes.

| Proyecto | Encontradas | Visitadas | Nombres de campos | Reglas | Permisos |
| --- | --- | --- | --- | --- | --- |
| Anime-WebSite | 95 % | 75 % | 99 % | 83 % | 89 % |
| java-springboot-courier | 80 % | 67 % | 12 % | — | 0 % |
| Fleure-Flower | 100 % | 44 % | 84 % | 94 % | 100 % |
| invento | 100 % | 21 % | 30 % | 100 % | 100 % |
| cbt-flask | 100 % | 17 % | 10 % | — | 100 % |
| online-voting-system, mini-digi, PhoneCareHub, FitPlan | no terminan: piden una respuesta | | | | |
| Django-eCommerce-Website | no termina: el navegador murió dos veces | | | | |

Las causas, con el supuesto falso de cada una y su solución general, están en `registro-de-errores.md` (de E-13 en
adelante). Dos de las que aparecieron al repetirlos no eran de los proyectos y afectaban a cualquiera: leer cada
elemento de una página por separado (E-35, diez veces más lento) y esperar sin límite a una tabla que la aplicación
retiene (E-34).

## Los mismos, después de corregir (ya no es a ciegas)

`Anime-WebSite` no se ha repetido. Los demás terminan todos, con sus usuarios de prueba dentro.

| Proyecto | Visitadas, a ciegas | Visitadas | Nombres de campos | Reglas | Permisos |
| --- | --- | --- | --- | --- | --- |
| online-voting-system | no terminaba | 97 % | 100 % | 100 % | 100 % |
| FitPlan | no terminaba | 97 % | 85 % | 83 % | 100 % |
| invento | 21 % | 95 % | 86 % | 90 % | 100 % |
| java-springboot-courier | 67 % | 93 % | 91 % | una sola, dicha de otra forma | 100 % |
| mini-digi | no terminaba | 90 % | 98 % | 89 % | 94 % |
| PhoneCareHub | no terminaba | 90 % | 80 % | 93 % | 100 % |
| cbt-flask | 17 % | 83 % | 95 % | 70 % | 100 % |
| Fleure-Flower | 44 % | 83 % | 98 % | 97 % | 100 % |
| Django-eCommerce-Website | no terminaba | 79 % | 94 % | 95 % | 100 % |

# Decimosexta corrida: repetición de los conocidos (2026-12-25)

Los 42 conocidos con la versión posterior a la sexta ronda (`b59c31d`). Terminan 41, y `rails-base-app` se cortó por
falta de disco en la máquina de pruebas. 39 quedan igual o suben (suben `inventory-management-system`, `warehouse`,
`django-ecommerce` y las reglas de `SafeZone`) y dos perdían una página cada uno: `/verify-email`, que solo ve una cuenta
sin confirmar. Era un efecto de E-37, que confirma las cuentas de prueba.

Al buscar esas dos páginas aparecieron siete errores más, de E-53 a E-60 en `registro-de-errores.md`. Repeticiones
después de corregir:

| Proyecto | Visitadas | Nombres de campos | Reglas | Permisos |
| --- | --- | --- | --- | --- |
| SafeZone | 100 % (96) | 100 % | 92 % (90) | 100 % |
| rails-base-app | 83 % (67) | 100 % (0) | 100 % (—) | 100 % (0) |
| pingcrm | 100 % | 90 % (82) | 100 % | 100 % |
| PhoneCareHub | 90 % | 86 % (80) | 88 % (93) | 100 % |
| super-blog | 100 % | 71 % | 55 % | 100 % |
| ordering | 92 % (96) | 45 % (40) | 57 % (55) | 100 % |

Entre paréntesis, el valor anterior cuando cambia. Las reglas de `PhoneCareHub` bajan porque ahora hay más campos
reconocidos y a los nuevos aún les faltan reglas. Una corrida de `SafeZone` dio 58 %: el servidor falló una vez al
entrar el administrador y Bunji lo tomó por una contraseña rechazada (E-55).

# Decimoséptima corrida: séptima medición a ciegas (2026-12-25)

Diez proyectos nuevos, 266 páginas inventariadas aparte, con la versión congelada `c9e0a3f`. Terminan 6 de 10. Durante la
medición se usó la misma máquina para corregir, así que alguna corrida pudo ir más lenta. Cada celda es «a ciegas →
después de corregir»; lo segundo ya no es a ciegas. El comparador trata desde aquí como iguales dos listas de valores en
distinto orden.

| Proyecto | Visitadas | Nombres de campos | Reglas | Permisos |
| --- | --- | --- | --- | --- |
| ecommerce-ssr-express | 33 → 100 % | 44 → 100 % | 88 → 84 % | 100 → 100 % |
| cptyres-system | 81 → 100 % | 95 → 95 % | 96 → 100 % | 100 → 100 % |
| ECommerceShopingWebsite | no terminaba → 95 % | 100 % | 94 % | 75 % |
| valoria-parfume-ecommerce | 28 → 93 % | 85 → 92 % | 91 → 98 % | 100 → 100 % |
| fixflow-app | 88 → 88 % | 76 → 74 % | 30 → 78 % | 100 → 100 % |
| mood_opus | no terminaba → 83 % | 90 % | 82 % | 100 % |
| Django_Ecommerce_Applictaion_Unify_Store | 62 → 75 % | 74 → 78 % | 91 → 100 % | 33 → 67 % |
| srmXhealthsync | 81 → 61 % | 98 → 98 % | 73 → 71 % | 0 → 56 % |
| AmmaPickles-Ecommerce | no terminaba → 57 % | 67 % | 64 % | 100 % |
| DigiTechHealth | no termina, ni antes ni después | | | |

`srmXhealthsync` baja en páginas porque ahora entran sus tres usuarios y los 20 minutos no alcanzan para recorrerlos;
antes solo miraba un visitante. Los 42 conocidos **no** se han repetido con estos cambios.

# Decimoctava corrida: los conocidos con el agente (2026-12-26)

Los 41 conocidos con el agente que deja lista la aplicación (D-25): suben 14 cifras y bajan 6, y `django-locallibrary`
dejó de terminar (E-88, corregido). En todos los que terminan entran todos los usuarios. El agente solo hizo falta en
`fredbet`, donde creó a los tres que faltaban. Antes se probó con ocho proyectos que fallaban al arrancar o al entrar:
los ocho terminan con todos sus usuarios dentro (17 de 17).

# Decimonovena corrida: octava medición a ciegas (2026-12-26)

Diez proyectos nuevos, 383 páginas y 288 formularios, elegidos e inventariados por un agente aparte, con la versión
congelada `ca2e5ee`. Es la primera ronda con la reparación y el agente encendidos. Las respuestas las da otro agente que
solo ve lo que Bunji envía: hace de LLM, no es el de producción. **Terminan 8 de 10, y en los 8 entran todos los
usuarios (18 de 18).** La meta era 8. En las rondas 4 a 7 terminaron 5, 5, 5 y 6.

| Proyecto | Visitadas | Nombres de campos | Reglas | Permisos | Reparaciones | Turnos del agente |
| --- | --- | --- | --- | --- | --- | --- |
| Computer-Spare-Parts (Spring) | 100 % | 93 % | 29 % | 100 % | 0 | 0 |
| Jail-Vms (Laravel) | 97 % | 92 % | 97 % | 100 % | 0 | 12 |
| hotelhub (Django) | 96 % | 100 % | 86 % | 100 % | 0 | 0 |
| WorkHub-AI (Flask) | 93 % | 79 % | 73 % | 90 % | 1 | 4 |
| Gamezone (Express, MongoDB) | 93 % | 93 % | 76 % | 100 % | 1 | 5 |
| budget_app (Rails) | 78 % | 100 % | 75 % | 100 % | 0 | 0 |
| planvio (Laravel, Livewire, Filament) | 68 % | 56 % | 67 % | 100 % | 0 | 5 |
| Vesture (Django) | 11 % | 97 % | 87 % | 73 % | 1 | 5 |
| internara (Laravel, Livewire) | no termina: pide una respuesta | | | | | |
| Health-Care (Next.js) | no termina: pide una respuesta | | | | | |

`Vesture` cuenta como terminado, pero su resultado no sirve: casi todas sus páginas dieron 404 (E-92). Los dos que no
terminan se detuvieron por la misma pregunta innecesaria (E-91). Sin el agente habrían terminado como mucho con usuarios
dentro los tres que no lo usaron.

Después de corregir (ya no es a ciegas): `Vesture` pasa de 11 a 86 % de páginas, 100 % de campos y 87 % de reglas;
`Health-Care` termina con 68 % de páginas, y en la repetición siguiente baja a 10 % (E-99, sin analizar). **En pausa a
petición del dueño el 2026-12-26:** quedan por repetir `internara` y `Unify_Store`, y los conocidos con los últimos
arreglos.

Retomado el mismo día. La baja de `Health-Care` era una entrada falsa (E-99), no un retroceso. Con la comprobación nueva se
repasaron las entradas de la octava ronda: en los ocho proyectos que terminaron los 18 usuarios acaban en páginas que
exigen sesión, así que el resultado a ciegas se mantiene. `Unify_Store` ya abre el panel al administrador (81 % de
páginas).

## Vigésima corrida: los 42 conocidos con la versión `3bebbac`

Comparados con la última vez que se midieron todos (`before/pool20.json`):

- Los 42 terminan y en los 42 entran todos sus usuarios de prueba.
- Suben 18 cifras y bajan 5. Suben, entre otros, `webauthn-with-devise` (páginas de 62 a 88 %),
  `inventory-management-system` (páginas de 74 a 89 %, reglas de 48 a 96 %) y `rails-base-app` (de 0 a 100 % en campos y permisos).
- Tres bajadas son de presupuesto: `django-locallibrary-tutorial` (páginas de 89 a 84 %) y `fredbet` (de 88 a 86 %) llegan al
  límite de estados (E-80, E-100), y `ordering` (de 96 a 92 %) agota los 20 minutos (E-81).
- Las otras dos son de `super-blog` (reglas de 55 a 50 %) y `albumy` (campos de 93 a 91 %). Están sin analizar.

## Repetición de `Health-Care` e `internara` (`3bebbac`)

Repeticiones, no medición a ciegas. El modelo lo sustituyó un agente que solo veía lo que Bunji le enviaba.

| Proyecto | Páginas visitadas | Campos | Reglas | Permisos | Usuarios |
| --- | --- | --- | --- | --- | --- |
| `Health-Care` | 100 % | 60 % | 73 % | 100 % | 3 de 3 |
| `internara` | 93 % | 8 % (31 % sin contar el prefijo) | 21 % | 100 % | 4 de 4 |

- En `internara` el inventario llama a los campos `form.email`, como Livewire, y Bunji los llama `email`: 68 de los 256 solo difieren
  en ese prefijo. El comparador no se ha cambiado. La causa principal es otra: gastó el límite de 200 estados sin probar un
  formulario, y los de crear y editar están en ventanas que se abren con un botón (E-80).
- En `Health-Care` el arreglo del cliente de Prisma vive en el contenedor: al paquete del cliente no llegaría (E-97).

La primera versión de los arreglos E-80 y E-100 (`cc1813c`) no cambió ninguna cifra en `fredbet` ni en `django-locallibrary-tutorial`.
Las causas reales están en el registro (E-100 y E-102).

## Límite de estados y orden de los clics (E-80, E-100, E-102, E-105)

Repeticiones con proyectos ya vistos. `g` lleva los arreglos del límite y `h` añade el orden de los clics.

| Proyecto | Páginas visitadas (antes, g, h) | Campos | Reglas |
| --- | --- | --- | --- |
| `django-locallibrary-tutorial` | 84, 95, — | 100 | 100 |
| `fredbet` | 86, 88, 88 | 82, 82, 82 | 82, 80, 80 |
| `internara` | 93, 93, 93 | 8, 15, 18 | 21, 33, 36 |
| `Health-Care` | 100, 100, 100 | 60, 60, 60 | 73, 73, 73 |
| `inventory-management-system` | 89, —, 89 | 94, —, 94 | 96, —, 97 |
| `SafeZone` y `microblog` | igual | igual | igual |

En `internara` el comparador exige el nombre con el prefijo de Livewire (`form.email`). Si se cuenta también el campo que Bunji
llama `email`, encuentra el 31 % antes, y el 70 % en la última. Lo que falta depende sobre todo de los datos: solicitudes, entregas y
convocatorias que no existen en la base de prueba. `internara`, `Health-Care` e `inventory-management-system` siguen agotando los
20 minutos.

## En qué se va el tiempo de la exploración (E-110)

`ordering` con los mismos 20 minutos de límite. La última columna corre sin ningún otro proyecto al lado.

| | Antes (dos a la vez) | Lectura con un solo mensaje (dos a la vez) | Lo mismo, a solas |
| --- | --- | --- | --- |
| Páginas leídas | 934 | 1012 | 1052 |
| Leer | 9 min 07 s | 7 min 15 s | 6 min 33 s |
| Esperar a que la red se calme | 6 min 37 s | — | 6 min 55 s |
| Cargar y pulsar | 1 min 28 s | — | 1 min 34 s |
| Páginas visitadas / campos / reglas | 92 / 56 / 56 | 92 / 56 / 56 | 92 / 56 / 56 |

La sospecha era que frenaba la máquina de pruebas, por correr varias aplicaciones a la vez. No se confirma: a solas lee solo un 4 % más
de páginas y las cifras son las mismas. Lo que falta en `ordering` no se arregla con más velocidad ni con más máquina.

## Los 42 conocidos con todos los cambios de la fase (tanda `known3`)

Terminan los 42 y entran los 55 usuarios de prueba. Comparados con la tanda anterior (`3bebbac`), 38 quedan igual y 4 cambian:

| Proyecto | Cambio |
| --- | --- |
| `Django-WebApp` | páginas visitadas, de 79 a 86 % |
| `django-locallibrary-tutorial` | páginas visitadas, de 84 a 95 % |
| `inventory-management-system` | páginas encontradas, de 96 a 100 %; reglas, de 96 a 97 % |
| `fredbet` | páginas visitadas, de 86 a 88 %; reglas, de 82 a 80 % |

`fredbet` baja en reglas a la vez que encuentra más campos (de 71 a 76 % contando su pantalla). Lo que falta en él es casi todo del mismo
tipo: que un valor no se puede repetir.

| Media de los 42 | % | Proyectos al 100 % |
| --- | --- | --- |
| Páginas encontradas | 99,5 | 40 de 42 |
| Páginas visitadas | 90,9 | 17 de 42 |
| Nombres de campos | 94,9 | 26 de 42 |
| Reglas | 84,1 | 20 de 42 |
| Permisos | 96,4 | 34 de 39 |

No son cifras a ciegas: Bunji se corrigió mirando estos proyectos. Del modelo solo hizo falta en `fredbet` (dos consultas), y lo sustituyó
un agente que ya conocía el proyecto. `ordering` e `inventory-management-system` siguen agotando los 20 minutos, y
`django-locallibrary-tutorial` llega al límite de estados.

### Pruebas de integración y aceptación al cierre de la fase (2026-12-26)

Con Docker y Chromium, con el código de `a08a476`. Todo pasa salvo `TestEJE01_2_WebServiceAndPort`, que
espera la decisión de BL-018. Cinco pruebas de `internal/pack` fallaron la primera vez porque la imagen de `wollomatic/socket-proxy` no
estaba en la máquina: las pruebas la suponen descargada, mientras que `bunji package` la descarga si falta. Con la imagen, pasan.

## Cuánto depende Bunji del modelo (2026-12-28)

Los diez proyectos de la octava ronda, desde cero y sin ningún modelo que repare ni prepare usuarios. «Antes» es `a08a476`; «con las
entregas» es `fa5aa8f`, con el trabajo de otro desarrollador (`docs/encargo.md`). La columna del modelo capaz es la octava ronda.

| Proyecto | Con un modelo capaz | Sin modelo, antes | Sin modelo, con las entregas |
| --- | --- | --- | --- |
| hotelhub | termina, entran todos | termina, entran todos | igual |
| Computer-Spare-Parts | termina, entran todos | termina, entran todos | igual |
| Vesture | termina, entran todos | se detiene | termina (82 % de páginas), entra 1 de 2 |
| budget_app | termina, entran todos | termina, no entra nadie (E-114) | igual; corregido después, entran todos |
| Jail-Vms | termina, entran todos | termina, no entra nadie (E-115) | igual |
| planvio | termina, entran todos | termina, no entra nadie (E-115) | igual |
| internara | se detiene | termina, no entra nadie (E-117) | igual |
| WorkHub-AI | termina, entran todos | se detiene | se detiene (E-113) |
| Gamezone | termina, entran todos | se detiene | se detiene (E-118) |
| Health-Care | se detiene | se detiene | se detiene (E-116) |
| **Terminan** | **8** | **6** | **7** |
| **Con todos los usuarios dentro** | **8** | **2** | **2** |

Las entregas ayudan poco porque miran la construcción y la fila del usuario, y lo que más falla está en medio: los datos no se cargan.

Después de corregir E-114, `budget_app` entra sin modelo (78 % de páginas, como en la octava ronda): son 3 de 10 con todos los usuarios.
`WorkHub-AI` sigue sin arrancar (E-120).

## Novena ronda a ciegas, sin modelo (2026-12-29)

Diez proyectos nuevos (297 páginas, 162 formularios, 630 campos), elegidos por sorteo con el método de la ronda 8. Versión congelada `a7bfc4a`, sin modelo, de dos en dos.

| Proyecto | Páginas | Campos | Reglas | Permisos | Usuarios |
| --- | --- | --- | --- | --- | --- |
| `school-management` (Laravel 10) | 100 % | 100 % | 100 % | 100 % | 3 de 3 |
| `TestVault` (Flask) | 100 % | 100 % | 80 % | 100 % | 1 de 1 |
| `ResQ` (Express) | 100 % | 91 % | 86 % | sin dato | 1 de 1 |
| `shopline` (Rails 8) | 97 % | 97 % | 95 % | 100 % | 2 de 2 |
| `ecommerce-website-` (Django) | 89 % | 92 % | 88 % | 100 % | 2 de 2 |
| `air-ticket-system` (Flask) | 96 % | 57 % | 35 % | 0 % | 0 de 3 |
| `wareshouse-management-system` (Laravel + Livewire) | 3 % | 82 % | 92 % | 100 % | 0 de 2 |
| `Rural-Health-AI` (Django) | no construye | | | | |
| `E-Commerce` (Spring) | no construye | | | | |
| `Gas-Agency-System` (Next.js) | no construye | | | | |

**Salen bien 5 de 10**, y los cinco pasan los cinco módulos. Sin modelo, la ronda 8 dio 3 de 10 la primera vez.

Los tres que no construyen chocan con la red de esta sesión: GitHub responde 403 a la verificación de Python, `archive.apache.org` corta la descarga de Maven y se corta la del navegador de Puppeteer.
No se desactivó ninguna verificación. No se cuentan como aciertos ni se descartan: en dos de ellos Bunji había renunciado antes, sin motivo, al `docker-compose` del proyecto (E-151).

En el 96 % de `air-ticket-system` hay páginas que se vieron sin sesión: sin usuarios dentro no vale como acierto.

