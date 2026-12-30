# Plan por módulos (2026-12-28)

Pedido del dueño: dejar de arreglar proyecto por proyecto. Diagnosticar cada módulo por separado, encontrar la causa común y resolverla con un
algoritmo general. Una regla solo se acepta como ayuda.

## Dónde falla, visto por primera vez

40 proyectos en su primera corrida a ciegas (rondas 5 a 8), antes de corregir Bunji mirándolos. Cada uno cuenta en el **primer** módulo que falla.

| | Construir y arrancar | Datos | Usuarios | Exploración | Modelo | Reglas | Bien | Total |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Laravel | 2 | 2 | 2 | 2 | | 1 | 2 | 11 |
| Django | 2 | | 1 | 3 | | | 1 | 7 |
| Next.js | 2 | | 2 | | | | | 4 |
| Express | | | 1 | | | 2 | 1 | 4 |
| Spring | 1 | | 1 | | | 2 | | 4 |
| Rails | 3 | | | 1 | | | | 4 |
| Flask | 1 | | 1 | | | 1 | | 3 |
| Otros | 1 | | 1 | | 1 | | | 3 |
| **Total** | **12** | **2** | **9** | **6** | **1** | **6** | **4** | **40** |

«Exploración» es ver menos del 80 % de las páginas; «reglas», encontrar menos del 80 %. Las versiones de Bunji son distintas en cada ronda, y con tan
pocos proyectos por tecnología no se puede decir que una esté lista. Lo que sí se ve:

- **23 de 40 fallan antes de explorar.** Lo que viene después apenas se llega a medir.
- **Los fallos se reparten entre todas las tecnologías.** Separar por framework sirve para informar, no para arreglar: la causa está en el módulo.

## Por qué las reglas no convergen

Tres módulos **adivinan** a partir de un texto (un mensaje de error, un nombre de columna) y no **observan** el efecto de lo que hacen. Cada texto nuevo
pide otra regla. La comprobación de entrada, por ejemplo, se ha corregido al menos cuatro veces (E-65, E-99, E-104 y E-114).

El cambio es el mismo en los tres: **un estado que se puede medir, acciones que lo cambian, y aceptar una acción solo si la medida mejora.**

## Módulo 1 — Usuarios (9 fallos)

**Causa.** Bunji escribe a mano una fila que imita a un usuario. Tiene que acertar la tabla, el cifrado, las columnas de confirmación y el rol de cada
aplicación.

**Algoritmo A: aprender del registro de la propia aplicación.**

1. Foto de la base de datos (filas de cada tabla).
2. Registrar un usuario por la interfaz, como haría una persona.
3. Segunda foto. La diferencia es, sin adivinar nada, lo que la aplicación escribe para un usuario válido: qué tablas, qué columna es el correo, cuál la
   contraseña ya cifrada, qué filas asociadas.
4. Para cada rol, copiar ese conjunto de filas con otro correo. La contraseña cifrada vale tal cual, porque la contraseña es la misma.
5. El rol se cambia probando los valores que existen en la columna o en la tabla de roles, y se acepta el que abre páginas que antes estaban cerradas.

**Cobertura medida:** 39 de los 40 proyectos tienen registro en su código, y 8 de los 9 que fallan aquí. No depende del framework. Sin registro, o si pide
algo que el sandbox no tiene, se sigue como hoy.

**Algoritmo B: saber si se ha entrado, comparando.** Se eligen páginas que un visitante no puede ver. Tras enviar la entrada se vuelven a pedir. Si alguna
se abre, hay sesión; si ninguna, no. Sustituye a mirar direcciones, códigos y textos de la página de llegada.

## Módulo 2 — Datos (2 fallos propios, y causa de parte de los 9 de usuarios)

**Causa.** Bunji ejecuta las órdenes en un orden fijo y decide por el texto del error.

**Algoritmo: punto fijo sobre el estado de la base.** El estado es la huella de la base: tablas y número de filas. Hay una lista de órdenes conocidas
(migrar, sembrar, las del desarrollador). Se ejecutan todas; las que fallan vuelven a la lista. Mientras alguna cambie la huella, se da otra vuelta a las
pendientes. Se para cuando una vuelta no cambia nada. El orden correcto sale solo, sin leer el error, en cualquier framework.

Las órdenes de datos se ejecutan en modo de desarrollo y sin nadie que confirme, que es para lo que están pensadas.

## Módulo 3 — Construir y arrancar (12 fallos)

**Causa.** Cada reparación se elige por una tabla de textos (cabecera → paquete, mensaje → variable).

**Algoritmo A: búsqueda con medida de avance.** Cada intento tiene una nota que se puede medir: pasos de construcción completados, proceso vivo, puerto
abierto, respuesta por debajo de 500. Una reparación se queda solo si la nota sube; si no, se deshace. Generaliza lo hecho en E-113 y E-120.

**Algoritmo B: consultar en lugar de recordar.** El índice de archivos de Debian dice qué paquete contiene `ffi.h` o `pg_config`: sustituye a una tabla
escrita a mano por una respuesta exacta para cualquier archivo.

**Algoritmo C: la aplicación en su propia dirección.** Hay `.env.example` con `APP_URL=https://example.com` y cookies solo para HTTPS: la aplicación
arranca, pero manda al navegador fuera del sandbox. Todavía por comprobar en marcha con `planvio` e `internara`.

**Descartado por poca cobertura:** leer el Dockerfile o el compose del proyecto (10 de 40) y su integración continua (8 de 40).

## Módulos 4 y 5 — Exploración y reglas

No se tocan todavía. Buena parte de sus fallos puede venir de los módulos anteriores, y medirlos antes sería engañoso.

## Cómo se comprueba cada módulo por separado

- **Una nota por módulo**, con su propia comprobación: arranca y responde; las tablas tienen filas; cada rol entra; páginas vistas; reglas encontradas. Un
  informe dice, por proyecto y tecnología, el primer módulo que falla.
- **Banco de trabajo y banco de examen.** Los proyectos ya vistos sirven para desarrollar. La nota que cuenta sale de proyectos que nadie ha mirado.
- **Condición para aceptar un cambio:** debe explicar al menos tres proyectos de dos tecnologías, y funcionar en alguno que no se usó para diseñarlo.
  Si solo sirve a uno, no entra: se responde con una pregunta al desarrollador.
- **Un módulo está listo** cuando supera el 90 % en proyectos nuevos. No se pasa al siguiente mientras tanto.

## Orden y regla de paso

Decidido por el dueño: **no se pasa al módulo siguiente hasta que pase la gran mayoría en el anterior.** El orden es el de la cadena, porque un módulo no
se puede medir si el anterior falla:

1. **Construir y arrancar.** Pasa si la aplicación queda en marcha y responde.
2. **Datos.** Pasa si las órdenes de datos terminan o las tablas tienen filas.
3. **Usuarios.** Pasa si entran todos los usuarios de prueba. Los dos primeros algoritmos ya están escritos (atravesar la puerta y que la aplicación cree sus
   usuarios); se probarán a fondo cuando pasen los módulos 1 y 2.
4. **Exploración** y 5. **Reglas.**

Banco de trabajo: los 40 proyectos de la tabla, sin ningún modelo. Paso: 90 % (36 de 40). Después, la misma nota con proyectos que nadie ha mirado.

## Resultado de los módulos 1 a 3 (2026-12-29)

Los 40 proyectos, con una sola versión y sin ningún modelo. **Pasan 36 de 40, justo el mínimo fijado**, y se pasa a la exploración.

| Tecnología | Pasan | De |
| --- | --- | --- |
| Laravel | 9 | 11 |
| Django | 7 | 7 |
| Spring | 4 | 4 |
| Express | 3 | 4 |
| Next.js | 3 | 4 |
| Rails | 4 | 4 |
| Flask | 3 | 3 |
| Otros y PHP sin framework | 3 | 3 |

Los cuatro que fallan arrancan y tienen datos; ninguno deja entrar a sus usuarios: `Gamezone` (código por SMS), `internara` (clave que solo sale por
la consola), `Family-Vault` (error propio en su formulario) y `build-an-ecommerce` (Laravel 4, contesta sus errores con un 200).
`crud-springboot-thymeleaf` cuenta como aprobado porque no tiene roles ni inicio de sesión.

**Límite de esta cifra:** Bunji se corrigió mirando estos 40 proyectos. No dice cuánto acertará con otros, y el 90 % en proyectos nuevos, que es la
condición para dar un módulo por listo, sigue sin medirse.

## Resultado del módulo 4, exploración, y corrección del 3 (2026-12-29)

**El módulo 3 estaba mal medido.** Se contaba «entra» y no «es quien dice ser». `WorkHub-AI` y `Jail-Vms` entraban con otro papel, así que la nota real era
34 de 40. Con los arreglos E-130 a E-132 los dos entran con el suyo, comprobado contra el inventario, y vuelve a **36 de 40**.

**Exploración: 36 de los 36 proyectos con usuarios visitan al menos el 80 % de sus páginas.** Los 33 primeros se midieron con la versión anterior y
los tres que fallaban se repitieron con la nueva:

| Proyecto | Antes | Ahora | Causa general |
| --- | --- | --- | --- |
| `Jail-Vms` | 32 % | 97 % | E-130, E-131 |
| `WorkHub-AI` | 54 % | 93 % | E-130, E-132 |
| `srmXhealthsync` | 64 % | 97 % | E-133 |

`Vesture`, `Fleure-Flower` y `DigiTechHealth`, repetidos como control, quedan igual. Los otros 30 no se han repetido con la versión nueva.
Ninguna cifra es a ciegas: Bunji se corrigió mirando estos proyectos.

## Módulo 5, reglas de validación: punto de partida (2026-12-29)

Se comparan las reglas de los campos que Bunji encuentra con las del inventario: **1074 de 1291 (83 %)**; 20 de 36 proyectos llegan al 80 %. Lo que falta se reparte así: referencia que debe existir, 39 en 14 proyectos; valor
único, 38 en 20; longitud máxima, 36 en 7; longitud mínima, 32 en 9; formato, 19 en 9.

Dos vías se compararon antes de elegir:

| Vía | Alcance |
| --- | --- |
| Enviar formularios válidos y ver qué columna cambia | 45 de 128: la mitad de esos formularios no se enviaron o la aplicación los rechazó |
| Leer las restricciones de la base y enlazar cada campo con su columna | no depende de que el formulario se acepte, ni del lenguaje |

Se eligió la segunda (E-134). La cifra se vigila junto con su contraria, las reglas que Bunji afirma y el inventario no tiene: 101 al empezar.

### Resultado de la segunda tanda (exp7 y exp8, 2026-12-29)

**1183 de 1327 reglas (89 %); 33 de 36 proyectos llegan al 80 %**, el mínimo para cerrar el módulo. Quedan por debajo `Health-Care` (76 %), `planvio` (76 %) y `srmXhealthsync` (75 %).

El cierre espera a comprobar E-148: en esa tanda `srmXhealthsync` bajó al 69 % de páginas y el administrador de `mini-digi` no llegó a abrir su panel, las dos por falta de tiempo.
Tampoco están revisadas todas las reglas que Bunji afirma y el inventario no tiene: 158 en esta medición, 147 en la anterior.

**Módulo cerrado: 34 de 36.** Con E-148, `srmXhealthsync` vuelve al 97 % de páginas y llega al 81 % de reglas. `Health-Care` sigue en el 76 % y `planvio` no se ha repetido.
Quedan abiertos E-149 (`mini-digi`, límite de peticiones de la aplicación) y E-150 (permisos de `srmXhealthsync`).
Ninguna cifra es a ciegas. Lo siguiente es una ronda con proyectos que Bunji no ha visto, con la versión congelada.

# Cierre del módulo «Construir y arrancar» (plan aprobado por el dueño, 2026-12-29)

En la lista de arriba es el 3; en la cadena es el primero, y se trabaja solo en él.

**Pasa un proyecto** si, sin modelo y sin ayuda: se construye y arranca; su página de inicio o la de entrada se ve de verdad (ni error ni página
vacía); y, si usa base de datos, está conectada.

**Se cierra el módulo** con las dos condiciones a la vez: 94 de los 104 proyectos conocidos y 27 de 30 nuevos, medidos con la misma versión.

1. Medir los 104 conocidos con una misma versión, solo hasta el arranque.
2. Medir 30 nuevos, repartidos entre Laravel, Django, Flask, Express, Next.js, Spring, Rails y PHP. No llevan inventario.
3. Agrupar los fallos por causa y empezar por la que afecta a más proyectos.
4. Resolver cada causa con un algoritmo general. Una causa de un solo proyecto, sin razón para darse en otros, se anota y no se programa.
5. Repetir los 104 y otros 30 distintos hasta cumplir las dos condiciones. Un proyecto ya visto no vuelve a contar como nuevo.

**No medible:** un proyecto cuya descarga corta la red de esta sesión. Se muestra aparte: ni es un acierto ni se sustituye en silencio.

## Primera medición del módulo (2026-12-29, sin modelo, misma versión)

| | Medidos | Pasan |
| --- | --- | --- |
| Conocidos | 104 | 87 |
| Nuevos, primera tanda | 32 | 11 |

- **Conocidos:** 9 de los 10 Spring no se construyeron porque `archive.apache.org` no respondía aquí (E-162). Los otros fallos son
  siete, casi todos de causa distinta, y un «no medible» (`Rural-Health-AI`: la red de la sesión impide verificar su Python).
- **Nuevos:** la diferencia con los conocidos es la medida de cuánto se había ajustado Bunji a los proyectos ya vistos. Causas, E-166 y
  E-169 a E-183. Dos no se pueden ejecutar tal como están publicados (`wifi-network-manager`, `university-board`) y `BEE` son 40
  ejercicios de un curso: se muestran aparte y no se sustituyen.
- **Cómo mide el banco:** abre la página de inicio con un navegador; si no sirve, la de entrada, y solo la acepta si muestra un campo
  de contraseña. No distingue por sí solo una página propia vacía de un fallo: esos casos se miran uno a uno.

La primera tanda ya no cuenta como nueva: los arreglos se hicieron mirándola. La nota del módulo saldrá de otra distinta.

## Segunda vuelta (2026-12-29, sin modelo)

| | Medidos | Pasan | Hace falta |
| --- | --- | --- | --- |
| Conocidos, versión `bunji.m1l` | 104 | **97** | 94 |
| Nuevos, segunda tanda, a ciegas | 32 | 18 | 29 |

- **Conocidos:** ninguno que arrancara ha dejado de hacerlo. No pasan `Blog_mini` (Python 2), `PlayChess`, `myStay`, `spring-realworld`
  (necesita un servidor de mensajes), `MongoDB-Chat-App` (su portada solo dice «Working»), `golang-gin-realworld` (una API sin
  páginas) y `Rural-Health-AI` (no medible aquí).
- **Nuevos, segunda tanda:** con los arreglos hechos después, 25 de 32; esa cifra ya no es a ciegas. Cuatro no pueden arrancar en
  ningún sitio tal como están publicados: `E-Menu`, `pembayaran-spp`, `Valley-eCommerce-prototype` y `Restaurant-Management-System`
  (E-199). Cuentan como fallos.
- El módulo **no se cierra**: falta la condición de los nuevos. La tercera tanda se mide con `bunji.m1l`.

## Tercera tanda nueva (2026-12-30, `bunji.m1l`, sin modelo)

**22 de 32 a ciegas** (las anteriores, 11 y 18). Django 4 de 4; Rails, Express, PHP y Next.js 3 de 4; Laravel, Flask y Spring 2 de 4.
Causas, E-210 a E-218. Dos proyectos no pueden arrancar en ningún sitio tal como están publicados (E-218).

## Tercera vuelta de los conocidos (2026-12-30, `bunji.m1o`, sin modelo)

**97 de 104**, los mismos que con `bunji.m1l`: los arreglos hechos tras la tercera tanda no empeoraron ninguno. La tercera tanda, con
esos arreglos, llega a 25 de 32; esa cifra ya no es a ciegas. La cuarta se mide con esta misma versión; sus candidatos de Flask y Next.js
se completaron con las mismas búsquedas y otro sorteo, porque la lista se había agotado.

## Cuarta tanda nueva (2026-12-30, `bunji.m1o`, sin modelo)

**16 de 32 a ciegas** (las anteriores, 11, 18 y 22). Desde la segunda no hay una subida clara: las causas que quedan son muchas y casi todas
aparecen en un solo proyecto. Se propuso al dueño dejar las tandas sin modelo y medir esta misma con el modelo como apoyo; hasta que
decida, el criterio de cierre no cambia y el módulo sigue abierto.
