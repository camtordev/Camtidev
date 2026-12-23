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
