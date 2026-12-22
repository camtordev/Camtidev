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
