# Bitácora de Bunji

Registro del avance por hito. La especificación (`docs/spec/`) es la fuente de verdad; aquí queda lo
que se hizo, cómo se verificó y qué quedó bloqueado.

- Bloqueos: [`bloqueos.md`](bloqueos.md) (abiertos: BL-003, BL-004 y BL-006; BL-009 a BL-014 resueltos el 2026-12-24)
- Cerebro `.bto` (fuera de la especificación, de `docs/vision.md`): [`brain.md`](brain.md)
- Corridas con proyectos reales: [`corrida-proyectos-reales.md`](corrida-proyectos-reales.md)
- Resultados de pruebas por historia: [`pruebas/`](pruebas/)
- Un archivo por módulo, escrito al terminarlo.

## Estado por hito

| Hito | Estado | Historias completadas | Pruebas | Bloqueos abiertos |
| --- | --- | --- | --- | --- |
| H0 — Prototipo P1 | Cerrado (D-13): 2 de 2 | — | peliculas y realworld levantados y reproducibles | BL-001, BL-002 (Laravel y Spring sin validar, RP-22) |
| H1 — Fundaciones | Hecho (base del MVP reducido, D-09) | HU-LLM-01 a 05, HU-ORQ-04, HU-OBS-02, HU-OBS-03, HU-CLI-05 (parcial), HU-CLI-06; T-COD-01 | U e I en verde; diferidas por D-04: T-ORQ-01.1, 01.2, 02.1, 03.1, 03.2, T-OBS-01.1, 01.2, T-CLI-05.2 | — |
| H2 — Entrada del proyecto | Hecho | HU-CLI-01 a 06; HU-ING-01 a 04 | U e I en verde; diferidas T-CLI-04.1, T-CLI-05.2 (D-04) | — |
| H3 — Modelo del sistema | Hecho (MVP reducido) | HU-MOD-01 a 05 | U e I en verde; T-MOD-05.2 cubierta en U al cerrar H9, I con F-LAR sin correr (BL-001) | — |
| H4 — Análisis estático | Casi hecho | HU-ANA-01, 03 a 06 (02 va en H6) | U en verde; T-ANA-06.1 parcial | BL-004 |
| H5 — Ejecución, datos y simuladores | Historias completas; I/A con Docker sin correr | HU-EJE-01 a 09; HU-DAT-01 a 05; HU-SIM-01 a 05 | Pasan las de F-CMP y F-INC; las de F-LAR y F-RS solo corren en CI (BL-001, BL-002); diferida T-DAT-04.2 (D-04) | — |
| H6 — Análisis en ejecución y exploración | Hecho | HU-EXP-01 a 09; HU-ANA-02; T-DAT-04.2 | U en verde; I con Chromium real en verde; A con Railpack sin correr en la sesión (BL-005); variantes F-LAR/F-RS sin correr (BL-001, BL-002); reanudación con `execution` reutilizada no relanza el sistema (abierto) | — |
| H7 — Revisión y empaquetado | Hecho | HU-REV-01 a 05; HU-EMP-01 a 05 | U en verde; I de EMP con Docker real en verde (sistema sintético: Postgres + nginx); I/A con F-LAR sin correr (BL-001, BL-005); imágenes solo por `.tar`, sin registro | BL-005 |
| H8 — Servidor de réplica y agente | Hecha (A sin correr) | HU-REP-01..11; HU-AGE-01..10; HU-OBS-01 | U, I y A en verde (E2E `TestReplicaFDemo`); sesiones: U e I con Docker real, A sin correr (BL-001, BL-005); diferida T-REP-07.2; pruebas E escritas, sin correr (BL-006) | BL-001, BL-003, BL-005, BL-006 |
| H9 — Regeneración | Hecho (A sin correr) | HU-REG-01 a 04 | U en verde; A con F-LAR sin correr (BL-001, BL-005) | BL-005 |
| H10 — Validación con proyectos reales | Bloqueado | — | Sin correr | BL-006 (API key), BL-001, BL-002 |

## H0 — avance de P1

Detalle en [`h0-p1.md`](h0-p1.md).

- `peliculas`: levantado con Railpack, 2 preguntas, 0 tokens y receta reproducible. Las respuestas sobre
  Fuseki están pendientes de aprobación del dev.
- `react-spring`, `laravel` e `incompleto`: pendientes de URL y commit.

## Pruebas diferidas (D-04)

| Prueba | Hito de la historia | Se ejecuta al cerrar | Motivo |
| --- | --- | --- | --- |
| T-CLI-04.1 | H2 | H6 | Revisa el plan de exploración |
| T-REV-02.2 | H7 | H9 | Requiere regenerar. Al cerrar H9: cubierta en U; la I con F-LAR sigue sin correr (BL-001, BL-005) |
| T-REV-02.3 | H7 | H9 | Requiere regenerar. Al cerrar H9: cubierta en U; la I con F-LAR sigue sin correr (BL-001, BL-005) |

Al cerrar H6 se agrega además la prueba que compara `testdata/fixtures/f-lar/model.json` con el modelo
producido por la exploración real; sus diferencias se registran aquí.

## Cambios de especificación aprobados

Aprobados por Humberto Campos Torrejón (dueño del proyecto). Cada cambio se aplicó solo en lo indicado.

| Fecha | Decisión | Cambio | Archivos tocados |
| --- | --- | --- | --- |
| 2026-11-01 | — | P1 pasa del repositorio `camtidev-spikes` (ya no existe) a `spikes/p1/`; se agrega `Rodrigo-Ux2/Ontologia_peliculas_terror` (commit `06b8acd`) como cuarto proyecto de P1 y el criterio pasa a 4 de 4 | `docs/spec/08-fase-0-...md` (antes `07-`), `docs/spec/04-arquitectura-de-codigo.md`, `CLAUDE.md` |
| 2026-11-01 | D-01 | Paquetes compartidos `internal/dbclone`, `internal/manifest` e `internal/i18n`; `cmd/bunji-replica` puede depender también de ellos y nunca de `seed` ni de `pack`; `Seeder.Clone` delega en `dbclone` | `docs/spec/04-arquitectura-de-codigo.md`, `11-modulo-cli-y-configuracion.md`, `15-modulo-datos-ficticios.md`, `20-modulo-empaquetado-y-despliegue.md`, `21-modulo-servidor-de-replica.md`, `CLAUDE.md` |
| 2026-11-01 | D-02 | Stack: `golang.org/x/time/rate` y `github.com/evanw/esbuild` (`pkg/api`) | `docs/spec/03-stack-tecnologico.md` |
| 2026-11-01 | D-03 | `llm.model` (obligatorio, potente) y `llm.fast_model` (opcional, barato); nuevos CA-CLI-01.7 y T-CLI-01.7 | `docs/spec/11-modulo-cli-y-configuracion.md`, `04-arquitectura-de-codigo.md`, `24-modulos-transversales.md` |
| 2026-11-01 | D-04 | Modelo de F-LAR hecho a mano para T-MOD-01.2, T-MOD-02.2 y T-MOD-04.1; T-CLI-04.1 y T-REV-02.2/02.3 diferidas; regla general de pruebas diferidas | `docs/spec/18-modulo-modelo-del-sistema.md`, `11-modulo-cli-y-configuracion.md`, `19-modulo-revision.md`, `10-convenciones-de-pruebas-y-protocolo-de-verificacion.md` |
| 2026-11-01 | D-05 | Bunji ejecuta `schedule:run` en cada tick del reloj controlable; F-LAR con tarea cada minuto; nueva redacción de T-EJE-07.2 | `docs/spec/14-modulo-ejecucion-sandbox.md`, `10-convenciones-de-pruebas-y-protocolo-de-verificacion.md` |
| 2026-11-01 | D-06 | Hash de capturas fuera del grafo canónico, en `evidence-index.json`; nueva redacción de T-EXP-04.2 | `docs/spec/17-modulo-exploracion.md`, `18-modulo-modelo-del-sistema.md` |
| 2026-11-01 | D-07 | `golangci.yml` → `.golangci.yml` con `spikes/` excluido; texto de Fase 0 completado; nueva sección "Reglas de código" (los archivos 05–23 pasan a 06–24) | `.golangci.yml`, `docs/spec/05-reglas-de-codigo.md` (nuevo), `docs/spec/00-indice.md`, `docs/spec/08-fase-0-...md`, `CLAUDE.md` |
| 2026-11-01 | D-08 | H1 a H4 pueden avanzar con H0 en curso y sin fallos; H5 no empieza hasta que P1 cumpla su criterio; repos públicos equivalentes como prueba provisional de la cascada, sin contar para el criterio | `docs/spec/08-fase-0-...md`, `docs/spec/09-plan-de-entrega.md`, `CLAUDE.md` |
| 2026-11-01 | D-09 | MVP reducido a un recorrido de punta a punta (generate, exploración mínima, modelo, réplica con agente) por presupuesto; resto de la spec posterior al MVP; sin agentes en paralelo; estilo caveman en chat y subagentes | `docs/spec/09-plan-de-entrega.md`, `CLAUDE.md` |
| 2026-11-01 | D-10 | P1 sigue con repos públicos (petclinic-reactjs, pingcrm, realworld) en lugar de los del dev; historias del MVP completas con todas sus pruebas; app de demo: pingcrm; D-08 se mantiene; prueba E al final | `docs/spec/08-fase-0-...md`, `docs/spec/09-plan-de-entrega.md` |
| 2026-11-01 | D-11 | P1 avanza provisionalmente con peliculas y realworld (2 de 2 construibles en la nube); habilita la ejecución en el producto; H0 se cierra con los 4 | `docs/spec/08-fase-0-...md`, `CLAUDE.md` |
| 2026-11-01 | D-12 | HU-REP-10 (acceso con token revocable, límite de tasa y autenticación básica opcional) entra al MVP reducido | `docs/spec/09-plan-de-entrega.md` |
| 2026-11-01 | D-13 | P1 se cierra con peliculas y realworld (2 de 2); Laravel y Spring quedan como riesgo abierto (BL-001, BL-002); app de demo sintética `f-demo` en lugar de pingcrm | `docs/spec/08-fase-0-...md`, `docs/spec/09-plan-de-entrega.md`, `CLAUDE.md` |
| 2026-11-01 | D-14 | Se revoca el MVP reducido (D-09): el MVP vuelve a ser el plan completo H1–H10; se conserva lo construido; se mantienen D-10, D-12 y D-13; agentes en paralelo solo para módulos sin relación; caveman se mantiene | `docs/spec/09-plan-de-entrega.md`, `CLAUDE.md`, `docs/estado-del-proyecto.md` |
| 2026-12-07 | D-15 | Se retira el CI (GitHub Actions) por ahora; los hitos se cierran con la suite U/I/A en verde en local y en una máquina con red normal para lo bloqueado en la nube | `.github/workflows/ci.yml` (borrado), `docs/spec/09-plan-de-entrega.md`, `CLAUDE.md`, `docs/plan-de-implementacion.md` |
| 2026-12-07 | D-16 | El producto pasa a llamarse Bunji: módulo Go `github.com/camtordev/bunji`, binarios `bunji` y `bunji-replica`, carpeta `.bunji/`, variables `BUNJI_*`. Quedan sin cambio la carpeta local del repo, el repositorio remoto (lo renombra el dueño en GitHub) y las referencias históricas a `camtidev-spikes` | todo el repositorio, `CLAUDE.md`, `docs/spec/` |
| 2026-12-23 | D-17 | Lectura de CA-EXP-05.1: las peticiones fallidas a hosts públicos de Internet (CDN, fuentes, analítica), inalcanzables desde el sandbox, no dejan la pantalla «con errores»; se registran en `external` de la ruta y en el cerebro. Los errores de JavaScript se atribuyen a ellas solo si falló un script externo. Resuelve BL-007 | `docs/spec/17-modulo-exploracion.md` (nota), `internal/explore`, `internal/brain`, `docs/bitacora/bloqueos.md` |
| 2026-12-23 | D-18 | El navegador de la exploración entra por el gateway como proxy y abre la dirección del host (la del chequeo de salud y la réplica), en lugar de la IP interna del contenedor. Resuelve BL-008 | `docs/spec/17-modulo-exploracion.md` (nota), `internal/explore`, `internal/explore/chrome`, `docs/bitacora/bloqueos.md` |
| 2026-12-24 | D-19 | Lectura de CA-EXP-05.1: un error de JavaScript idéntico en más de la mitad de las páginas (mínimo 5) se informa una vez y no marca cada pantalla. Resuelve BL-013 | `docs/spec/17-modulo-exploracion.md` (nota), `internal/explore/commonerrors.go` |
| 2026-12-24 | D-20 | Ampliación de CA-ING-01.2: también se copian `.env.sample`, `.env.dist` y `.env.template`; ningún otro `.env.*`. Resuelve BL-014 | `docs/spec/12-modulo-ingesta-de-codigo.md` (nota), `internal/ingest/exclude.go` |
| 2026-12-25 | D-21 | Lectura de CA-EXP-05.1: una pantalla que algún rol ve bien no queda «con errores» por lo que falla a otros; se informa en `roleProblems` y su acceso queda `error`. Resuelve BL-015 | `docs/spec/17-modulo-exploracion.md` (nota) | dueño |
| 2026-12-25 | D-22 | Lectura de CA-REV-01.2: una pantalla que funciona y solo tiene errores de JavaScript o peticiones fallidas se publica «con advertencia», no oculta. Resuelve BL-016 | `docs/spec/19-modulo-revision.md` (nota) | dueño |
| 2026-12-25 | D-23 | Redis es un servicio más del sandbox cuando el proyecto lo declara (dependencia, `.env.example` o compose): imagen fijada, sin puertos publicados, vacío al empezar. Resuelve BL-017 | `docs/spec/14-modulo-ejecucion-sandbox.md` (nota) | dueño |
| 2026-12-25 | D-24 | Lectura de CA-DAT-02.3: si falla el seeder del proyecto y nadie puede contestar, Bunji sigue con sus propios datos y lo avisa en el registro, el informe y los pendientes de revisión. Con alguien delante, sigue preguntando | `docs/spec/15-modulo-datos-ficticios.md` (nota) | dueño |
| 2026-12-26 | D-25 | El modelo deja la aplicación lista para usarse. Amplía ADR-007 y CA-EJE-03.3: además de la receta, puede leer la copia del proyecto y proponer órdenes que Bunji ejecuta **dentro del contenedor**, con la red cerrada, nunca en la máquina del dev ni sobre su código. Cada orden queda registrada para revisarla y se repite al reanudar. También puede pedir que un contenedor se reinicie, con sus archivos como están. Lo que falta en la imagen lo pide como cambio de receta, con las mismas operaciones y límites del agente de reparación; la aplicación se construye otra vez, como mucho dos veces, y así el arreglo llega al paquete del cliente. Ninguna propuesta puede apagar una verificación de seguridad | dueño |
| 2026-12-31 | D-26 | Sin API key, `bunji generate` lee el código y deja su cerebro, sin construir ni arrancar nada. Cambia CA-CLI-01.6 y T-CLI-01.6; una key rechazada sigue siendo un error (CA-CLI-01.2 no cambia) | Dueño |
| 2026-12-31 | D-27 | Pivote a `bto/2`: el producto es el cerebro, con el flujo de `docs/plan-bto2.md`. `bunji generate` escribe ese formato y visita con `--app` la aplicación ya encendida. Se borra `internal/brain`, el formato anterior, con sus pruebas | Dueño |
| 2026-12-31 | D-28 | La réplica es una opción: `bunji generate` termina con el cerebro, y con `--replica` sigue con la exploración, el modelo y la revisión que usan `review`, `package` y `deploy`. Las pruebas de aceptación que necesitan la réplica la piden con esa opción | Dueño |
| 2026-12-31 | D-29 | Por ahora el LLM ayuda en todo lo que haga falta. `bunji generate` lo usa por defecto para completar el cerebro: rellena reglas y permisos que el lector vio y no supo explicar, con una línea que lo pruebe, y dice para qué sirve cada pantalla, tarea y acción. `--llm map` o `--llm none` lo limitan. Cambia el nivel por defecto de ADR-036, que era `none` | Dueño |
