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
