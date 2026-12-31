# Revisión de la propuesta `bto/2` (2026-12-31)

Propuesta de otra IA: leer el código sin instalarlo ni ejecutarlo (`codemap`), conectarse a la aplicación que el dev ya tiene encendida
(`live`) y unir las dos cosas en un cerebro. **No está integrada.** Se revisó en una copia aparte.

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
