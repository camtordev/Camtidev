# Revisión de la propuesta `bto/2` (2026-12-31)

Propuesta de otra IA: leer el código sin instalarlo ni ejecutarlo (`codemap`), conectarse a la aplicación que el dev ya tiene encendida
(`live`) y unir las dos cosas en un cerebro. Se revisó en una copia aparte; la integración está al final.

## Comprobado

- El parche se aplica limpio; todo compila y pasan las pruebas de los 61 paquetes, también `archtest`.
- `golangci-lint` sí da incidencias (líneas largas, complejidad), como avisaba su autor.
- No añade dependencias.

## Medición independiente, solo código

75 proyectos con inventario que su autor no tenía (`cerebros/herramientas/inventarios-ciegos/`). Medidos una vez, sin corregir nada.
Todos dieron resultado; 49 s en total.

| | Pantallas | Campos | Reglas, de los campos hallados | Reglas, de todas | Permisos |
| --- | --- | --- | --- | --- | --- |
| Encontrado | 80 % (1483/1833) | 60 % (2398/3995) | 59 % (1068/1798) | 34 % (1068/3087) | 82 % (825/996) |
| Cierto de lo que afirma | 90 % (1483/1632) | 86 % (2398/2773) | 79 % (1080/1359) | | |

| Tecnología | Proyectos | Pantallas | Campos |
| --- | --- | --- | --- |
| Next.js | 4 | 98 % | 43 % |
| Flask | 9 | 91 % | 86 % |
| Django | 15 | 89 % | 89 % |
| Spring | 8 | 84 % | 74 % |
| Rails | 7 | 77 % | 46 % |
| PHP | 3 | 75 % | 71 % |
| Laravel | 18 | 73 % | 42 % |
| Express | 11 | 58 % | 53 % |

En 12 de los 75 halla menos de la mitad de las pantallas. Entre las causas: paneles de Filament, direcciones con idioma delante y
aplicaciones de una sola página dentro de Laravel.

## Comparación con el Bunji actual

Los 10 proyectos de la novena ronda, que ambos vieron por primera vez, sin modelo:

| | Pantallas | Campos | Reglas |
| --- | --- | --- | --- |
| Bunji actual (5 de 10 terminan) | 43 % | 39 % | 27 % |
| Solo código, `bto/2` | 95 % | 68 % | 30 % |

Donde el actual termina, encuentra más campos y reglas y los ha visto funcionar; donde no arranca, no da nada.

## Fallo grave: el recorrido puede borrar datos

El navegador bloquea POST, PUT y DELETE, pero sigue los enlaces por GET salvo que su nombre esté en una lista de palabras en inglés y
español. Comprobado con una aplicación de prueba: un enlace «Hapus» (borrar, en indonesio) eliminó un registro. El propio lector de
código sabe cuáles son: en los 75 proyectos encuentra 111 acciones por GET que escriben, y 78, en 21 proyectos, no están protegidas.

Como se conecta a la aplicación del dev y no a una copia, **no debe usarse con datos reales hasta corregirlo**: lo que el código dice que
escribe no se visita, y lo que no se sabe tampoco.

## Decisiones que necesitan al dueño

Los ADR-033 a ADR-036 figuran como decisión suya del 2026-12-30 y cambian el producto: el cerebro deja de necesitar una réplica, y Bunji
se conecta al sistema encendido del dev. Hay que confirmarlos antes de integrar.

# Integración (2026-12-31)

El dueño confirmó el cambio de rumbo (ADR-033 a ADR-036) y pidió integrar y arreglar.

## El recorrido ya no abre lo que puede escribir

La lista de palabras se sustituyó por una prueba positiva. El lector de código dice qué direcciones **demuestra** que solo muestran una
pantalla (`internal/codemap/opening.go`): dibujan una vista y, fuera de lo que espera a un formulario, no escriben. Una dirección que solo
redirige no está demostrada: es lo que hace un enlace que borra, se llame como se llame.

El navegador lo aplica en la puerta de la red (`internal/live/tab.go`), así que también cubre redirecciones y botones:

- fuera de lo demostrado solo se abren la portada, el login y la pantalla donde deja el login;
- lo que no se abrió queda en `Result.Avoided` y en `manifest.missing`;
- sin código (`--url` solo) el programa se niega, salvo con `--copy`.

| Comprobación | Resultado |
| --- | --- |
| Aplicación de prueba con «Hapus» | antes quedaban 2 registros de 3; ahora, 3 |
| `TestExplore` con enlaces y botones que borran por GET | pasa; quitando la protección, falla |
| Pantallas demostradas en los proyectos con inventario ciego | 1434 de 1483 (97 %); las otras casi siempre escriben de verdad |

Límites: no se sigue lo que hace por dentro cada función que llama una pantalla, salvo que su nombre diga que cambia algo. Los WebSocket
no se bloquean.

## `bunji generate` siempre deja un cerebro

La etapa `read` (`internal/cli/readstage.go`) va justo después de copiar el proyecto y antes de todo lo que puede fallar. Escribe
`read/code.bto`, y su página con `--html`. Si la aplicación no arranca, el mensaje de error dice dónde está; en `--json` es `code_brain`.
Respeta `exclude_paths` y nunca detiene la corrida. Pruebas en `internal/cli/readstage_test.go`.

Comprobado con el programa real y sin Docker en `E-Commerce` y `Gas-Agency-System`, dos que no arrancaban a ciegas: la corrida falla y deja
el cerebro, con 16 y 47 pantallas.

`bunji generate` sigue exigiendo un LLM válido antes de la primera etapa (CA-CLI-01.2 y 01.6), así que sin clave no llega a leer nada.
`bunji-brain --code` no la necesita. Cambiarlo toca criterios de aceptación: lo decide el dueño.

## Estilo

`golangci-lint` queda sin incidencias en todo el repositorio (los paquetes nuevos tenían 119). Los cerebros de 100 proyectos salen con el
mismo texto que antes de la limpieza.

## Pendiente

1. Que el arranque aislado confirme lo leído: hoy `bunji generate` escribe dos cerebros, el del código (`bto/2`) y el de siempre, y no
   los une.
2. Laravel, Express y Next.js, lo más flojo de la lectura.
