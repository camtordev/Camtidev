# Bunji — encargo de trabajo

Acompaña a `bunji-traspaso-esencial.md`, que explica el proyecto y trae el código principal. Lee primero sus secciones 1 a 9. Aquí están las
tareas y, al final, los archivos que faltan allí.

## Cómo trabajar

- Eres quien desarrolla. Haz **una entrega por respuesta**, en orden, y espera a que se revise antes de la siguiente.
- Si un archivo que necesitas no está en ninguno de los dos documentos, pídelo por su ruta. **No inventes** tipos, funciones ni firmas.
- Si puedes ejecutar código, compila y corre las pruebas. Si no puedes, dilo claramente al principio de la entrega.
- Si crees que una tarea está mal planteada, dilo antes de programarla y propón la alternativa.
- No cambies pruebas existentes para que pasen. Si una impide el trabajo, explica cuál y por qué.
- Recuerda los límites: 500 líneas por archivo, 60 por función, 120 columnas, sin dependencias nuevas, código en inglés.

**Formato de cada entrega:**

1. Resumen: qué cambia y por qué, en pocas líneas.
2. Archivos nuevos o cambiados, **completos**, cada uno precedido de su ruta desde la raíz. O un único `diff` en formato git.
3. Archivos borrados o renombrados.
4. Pruebas nuevas y qué demuestra cada una.
5. Qué se ejecutó, con su salida, y qué no.
6. Supuestos y dudas.

## La idea que une todo

Bunji lo usarán personas con modelos muy distintos, algunos pequeños y baratos. **Bunji diagnostica, prepara opciones y comprueba; el modelo
solo elige.** El agente libre de hoy se conserva como último recurso. Con un modelo pequeño, o sin ninguno, la mayoría de los
proyectos debería salir adelante.

## Entrega 0 — Opinión sobre el rumbo (sin código)

Una página como mucho: ¿es correcto el rumbo de la sección 7 del traspaso?, ¿qué cambiarías?, ¿qué dato te haría cambiar de opinión? Di también
qué riesgos ves en las entregas 1 a 6 y si las ordenarías de otra forma.

## Entrega 1 — Reparar la construcción eligiendo

**Hoy:** cuando falla la construcción o el arranque, y las correcciones fijas no bastan, `LLMRepairer.Repair` pide al modelo que escriba operaciones
(`RepairOp`) desde cero.

**Se quiere:** un paso anterior con opciones.

1. A partir de `*sandbox.Failure`, la receta y el proyecto, Bunji produce una lista corta de **candidatas**: hasta cinco, cada una con un
   identificador, una frase que la explica y sus `RepairOp` ya formadas y válidas (`applyOp` y `checkRecipe` deben aceptarlas).
2. Con una sola candidata clara, se prueba sin preguntar al modelo.
3. Con varias, el modelo recibe la causa del error y las opciones, y contesta solo `{"choice":"id"}` o `{"choice":"none"}`, validado con un JSON
   Schema. Un identificador que no está en la lista equivale a `none`.
4. Sin modelo, se prueban en el orden en que Bunji las da.
5. Una candidata ya probada no se vuelve a ofrecer. Con `none`, o si se agotan, se sigue con la reparación libre de hoy.
6. Cada intento queda en el registro de reparaciones, indicando si lo decidió Bunji o el modelo.

**Candidatas mínimas:** paquete del sistema que falta (cabecera, librería o programa no encontrado), versión del lenguaje incompatible, variable
de entorno obligatoria sin valor (con uno ficticio, nunca para una base de datos), orden de arranque ausente o incorrecta, y extensión de PHP
que falta.

**Se acepta si:** hay pruebas con registros de error realistas de Node, Python, PHP, Ruby y Java; se prueba el camino sin modelo, con elección
válida, con identificador inventado y con `none`; el contenido del registro va marcado como dato, igual que ahora; y no se guardan secretos.

## Entrega 2 — Dejar entrar a los usuarios eligiendo

**Hoy:** `internal/ready` da al modelo hasta 24 pasos libres. Un modelo pequeño se pierde.

**Se quiere:** la misma mecánica de la entrega 1 antes del agente libre. Bunji mira el resultado de cada entrada fallida (`explore.Login`), el
registro de la aplicación y las tablas, y clasifica la causa: no hay tablas, no hay usuario, contraseña mal cifrada, cuenta sin confirmar o inactiva,
cambio de contraseña pendiente, rol equivocado, otra página de entrada o error del servidor. Para cada causa ofrece acciones ya
escritas con lo que hoy existe: preparar los datos otra vez, cambiar la fila del usuario, reiniciar, o usar otra página.

Después de cada acción se comprueba con el navegador (`Checker`). Solo cuenta el usuario que entra. Lo que cambie datos queda registrado como
`Command`, para que se repita al reconstruir.

**Se acepta si:** hay una prueba por cada causa con los dobles de `agent_test.go`; una acción que no arregla nada no se repite; y el agente libre
sigue funcionando igual cuando nada de lo anterior sirve.

## Entrega 3 — Usuarios de better-auth y de Spring (E-109)

Bunji sabe crear usuarios con varios frameworks (`internal/seed/tableuser.go`, `springhash.go`). Faltan dos casos frecuentes:

- **better-auth** (Node): el usuario está en una tabla y la contraseña en otra de cuentas, cifrada con la librería del proyecto.
- **Spring:** usuarios con uno o varios roles en una tabla aparte.

Usa siempre la librería del propio proyecto para cifrar. Que se detecten por dependencias y esquema, nunca por el nombre de un proyecto.

## Entrega 4 — Tres preguntas al desarrollador

Cuando nada funciona y hay alguien delante, Bunji pregunta como mucho: cómo se arranca, con qué usuarios se entra y cómo se cargan los
datos. Usa `Question` y `Asker` de `internal/execution/cascade/assist.go`. Las respuestas se guardan en la receta, salvo las contraseñas, que
nunca se escriben en ella: propón cómo tratarlas. Sin nadie delante, termina con `ErrNeedsAnswer`, como ahora. Los textos van en español e inglés.

## Entrega 5 — Errores abiertos de construcción

- **E-95:** reunir de una vez las variables que el código exige (`internal/workbench/envnames.go`) y darles un valor ficticio, en lugar de descubrirlas
  arranque a arranque. Nunca inventar la dirección de una base de datos.
- **E-98:** reconocer los fallos de la máquina (disco lleno, red caída, límite de descargas) y decirlo, sin gastar reparaciones ni preguntar al modelo.
- **E-82:** un paquete de Python añadido se instala junto con las dependencias del proyecto, para no subir versiones que él fija.

## Entrega 6 — Reglas de valores únicos

Es la regla que más falta. Sacarla sin modelo: de los índices únicos de la base de datos en marcha y de las validaciones del código, y asociarla al
campo del formulario que escribe esa columna. Si el valor es único solo dentro de otro (por ejemplo, por usuario), debe decirlo. Ante la duda, no
afirmar nada: una regla falsa es peor que una que falta. Antes de empezar, pide los archivos de `internal/analysis/introspect` y `internal/seed/synth`
que necesites.

## Lo que no te toca

La otra parte del equipo se encarga de revisar, integrar, correr las pruebas con Docker y navegador, medir con proyectos reales y comparar
modelos. No declares que algo mejora un porcentaje: eso solo se sabe midiendo.
