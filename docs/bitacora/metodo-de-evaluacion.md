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
| `area_without_role`: 3 o más rutas bajo un mismo inicio negadas a todos los usuarios | si la zona existe, alguien puede entrar | `/admin` de `albumy`, `/staff` y `/student` de `student-management` |

**Prueba de la idea (2026-12-25)**, con un guion y 37 proyectos ya analizados, la mayoría con versiones anteriores de Bunji. Se
calcularon siete señales sin mirar el inventario, estas dos entre ellas. De los 12 proyectos sin ninguna, 10 estaban bien; de los
25 con alguna, 19 estaban flojos (menos del 85 % de páginas visitadas o del 70 % con camino).

Límites: «sin camino» y la medida de la guía salen del mismo grafo, así que en parte son lo mismo. Son proyectos ya
usados para corregir Bunji. Falta comprobarlo a ciegas.

## De qué está hecho lo que falta

Medido el 2026-12-25 sobre 667 páginas de los proyectos con interfaz (553 visitadas, 82 %). Las 114 que faltan tienen pocas causas:

| Causa | Páginas | Solución general |
| --- | --- | --- |
| Zona de un rol sin usuario de prueba | unas 28 | avisar de la zona (`area_without_role`) |
| Rutas con identificador sin un ejemplo válido | unas 25 | datos que las llenen, o más tiempo de exploración |
| Enlaces de un solo uso (restablecer, confirmar) | unas 15 | pedir el correo y seguir su enlace (`followMail`) |
| Detrás de un captcha | 13 | ninguna: se avisa |
| Resto: salidas, páginas de error y casos sueltos | unas 33 | se revisan una a una |

La idea de los enlaces es la de RESTler (<https://www.microsoft.com/en-us/research/publication/restler-stateful-rest-api-fuzzing>): una
petición *consume* un valor que otra *produce*, así que primero se ejecuta la que lo produce.

## Supuestos que resultaron falsos

Cada fila sale de un fallo real; lo que se conserva es el principio, que se aplica a proyectos que aún no se han visto.

| Bunji suponía | En realidad | Principio | Medido |
| --- | --- | --- | --- |
| Un 502 es «todavía no arrancó» | el gateway también lo da cuando la aplicación corta la conexión | mirar quién contesta, no solo el código | `flasky` termina sin ayuda |
| Lo que no se ve no tiene camino | un menú cerrado declara qué lo abre y adónde lleva | la página dice cómo se usa aunque su script no cargue | `fredbet`: de 11 a 46 de 57 páginas con camino |
| Un error en una página la inutiliza | muchas funcionan con un error de script | separar «falla» de «tiene un fallo» (D-22) | `E-Shop-Using-PHP`: de 4 a 16 de 17 |
| Solo los archivos que crean tablas forman la base | una secuencia numerada también las cambia | respetar el orden que el autor dejó escrito | `wde-online-shop`: el cliente ya no «entra» al panel |
| Un campo tiene siempre las reglas de su modelo | entrar o recuperar la contraseña no guarda nada | una regla vale para una acción, no para un nombre | `todo-rails-angular`: sin reglas de registro en el login |
| Quien ve el login es el rol que entra después | todavía es un visitante | el camino es de quien lo recorre | `todo-rails-angular`: 7 de 9 páginas con camino |
| Abrir una dirección a secas equivale a usarla | una búsqueda falla sin su término y funciona desde su formulario | juzgar una ruta por cómo la usa el sistema | siete páginas de tres proyectos ocultas por eso |
| Cada formulario enseña algo nuevo | una lista repite el mismo en cada fila | una fila representa a todas | `hotel-django`: 275 de sus 383 envíos eran de dos listas |
| El primer tramo de una dirección es siempre una pantalla | `/{url}` es un dato, si el framework da su lista de rutas completa | creer al framework antes que a una suposición | `urlhub`: cada enlace contaba como una pantalla |
| Un programa sin idioma configurado usa UTF-8 | el cliente de MySQL usa Latin-1 | declarar siempre la codificación | «montaña» se guardaba como «montaÃ±a» en MySQL |
| Un fallo de la infraestructura es un resultado | un navegador o una restauración pueden fallar una vez | reintentar antes de perder el trabajo | `urlhub` y `placement-cell` perdieron la corrida entera |
| Una redirección es un rechazo | una búsqueda sin su término vuelve a la portada | juzgar de nuevo cuando se aprende cómo se usa | `E-Shop-Using-PHP`: decía que el usuario no podía usar el buscador |
| Las palabras cercanas a un campo son sus valores | el código declara el tipo (`PurchaseStatus::class`), y otro valor rompe la página | la declaración vale más que el indicio | `inventory-management-system`: cinco páginas con error 500 (corregido, sin medir aún) |
| El formulario de una página se reconoce por el parecido de sus campos | la página dice qué componente contiene cada campo | leer la identidad antes que deducirla | «nombre» llevaba el máximo de otro formulario, 100 en vez de 150 (corregido, sin medir aún) |
| Las reglas de Express se comprueban a mano | muchos proyectos las declaran con `express-validator` | leer las bibliotecas de uso común, no solo el código propio | sus reglas se leen bien en tres proyectos (sin medir aún en una corrida) |
| Un sistema que arranca con su propio compose ya está listo para explorar | arranca vacío: sin datos ni restauración, sus páginas no enseñan nada | la base de datos es la que está en marcha, sea de quien sea | `inventory-management-system`: sin errores, pero sin registros (corregido, sin medir aún) |
| Una página sin errores está bien | una lista vacía tampoco falla | comprobar por qué mejora una cifra antes de atribuirla a un arreglo | los cinco errores 500 «desaparecieron» porque no había datos |

## Pendiente

- Reproducir cada camino en una sesión limpia antes de darlo por bueno (idea de Graph2Env, <https://arxiv.org/abs/2609.33429>).
- Medir las respuestas del asistente, no solo los datos en que se apoya.
