# Método de evaluación y mejora

Cómo se decide qué cambiar en Bunji y cómo se sabe si un cambio sirvió. Vale para las corridas con proyectos reales
(`corrida-proyectos-reales.md`).

## Ciclo

1. **Medir** sin ayudar a Bunji, y guardar el resultado antes de tocar nada.
2. **Hipótesis:** qué supuesto de Bunji es falso, no qué proyecto falla. «502 significa que la aplicación no arrancó» es un
   supuesto; «flasky no arranca» es un síntoma.
3. **Comprobarla** contra la aplicación en marcha o su código antes de escribir el arreglo.
4. **Arreglo general**, con una prueba que falla sin él y un caso contrario que debe seguir igual.
5. **Volver a medir** el mismo proyecto, y después los conocidos, por si algo empeoró.
6. **Medición a ciegas** con proyectos nuevos: la única que dice cuánto acierta Bunji. Los ya corregidos no cuentan.

Un arreglo que solo sirve a un proyecto no se hace, salvo que el caso sea común en aplicaciones actuales.

## Qué se mide

| Pregunta | Medida |
| --- | --- |
| ¿Cuánto encuentra? | páginas, campos, reglas y permisos frente a un inventario hecho aparte |
| ¿Es cierto lo que afirma? | reglas que el inventario no tiene, revisadas una a una contra el código |
| ¿Sirve para guiar? | páginas del inventario con un camino desde la portada, el login o la página que lo sigue |
| ¿Sabe cuándo falló? | dudas que Bunji señala por sí mismo frente a los fallos reales |

## Dudas que Bunji detecta solo

Bunji no tiene con qué comparar su resultado, pero algunas partes se contradicen entre sí. La idea viene de las pruebas
metamórficas (comparar varias ejecuciones entre sí cuando no se conoce la respuesta: <https://arxiv.org/abs/2208.09505>).
Se avisan en el log y en los pendientes de revisión; nunca cambian el modelo.

| Duda | Qué contradice | Origen |
| --- | --- | --- |
| `roles_alike`: dos roles vieron lo mismo en todas las rutas (5 o más) | los roles existen para hacer cosas distintas | en `wde-online-shop` el usuario «admin» no lo era |
| `screens_without_way`: páginas que un rol abrió y a las que no lleva ningún camino | alguien llega a ellas de alguna forma | menús cerrados y portadas ocultas |

**Prueba de la idea (2026-12-25)**, con un guion y 37 proyectos ya analizados, la mayoría con versiones anteriores de Bunji. Se
calcularon siete señales sin mirar el inventario, estas dos entre ellas. De los 12 proyectos sin ninguna, 10 estaban bien; de los
25 con alguna, 19 estaban flojos (menos del 85 % de páginas visitadas o del 70 % con camino).

Límites: «sin camino» y la medida de la guía salen del mismo grafo, así que en parte son lo mismo. Son proyectos ya
usados para corregir Bunji. Falta comprobarlo a ciegas.

## Pendiente

- Reproducir cada camino en una sesión limpia antes de darlo por bueno (idea de Graph2Env, <https://arxiv.org/abs/2609.33429>).
- Medir las respuestas del asistente, no solo los datos en que se apoya.
