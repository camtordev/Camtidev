# Replanteamiento (2026-12-25)

Análisis pedido por el dueño antes de seguir. Es una propuesta: no cambia la especificación ni ningún ADR.

## Hallazgo principal: se midió Bunji sin dos de sus cuatro capas

ADR-007 define la construcción en cascada: compose, Railpack, **agente de reparación** y **flujo asistido con el dev**.
En las rondas a ciegas las dos últimas estaban apagadas:

- El LLM simulado contesta siempre `{"operations":[]}` a una reparación (`poolbridge.py`). De 25 peticiones guardadas,
  22 se contestaron vacías; las otras 3 las contesté a mano.
- Las corridas son sin nadie que responda, y la primera pregunta las detiene.

Rondas 4 a 7, según los resultados guardados: 40 proyectos, terminan 21 (5, 5, 5 y 6). De los 19 que no terminan, **15 se
detienen al construir o arrancar**, y 14 de esos 15 acaban pidiendo una respuesta que nadie da. Los otros cuatro: datos (2),
exploración (1) y modelo (1).

La cifra «6 de 10» mide las reglas escritas a mano, no el producto diseñado.

## Qué se hizo en su lugar

Cada fallo se convirtió en una regla fija en el código. Hoy hay 645 expresiones regulares, 211 de ellas en ejecución (12 000
líneas). Cada una es correcta y tiene prueba, pero la variedad de proyectos no se acaba: la ronda 7 trajo unas doce causas
nuevas. Los que terminan mejoran; cuántos terminan, casi no.

## Qué funciona y se conserva

- Aislamiento, receta reproducible, base de datos restaurable, exploración con navegador, modelo con evidencia, revisión,
  réplica y agente.
- El principio «no inventar»: toda afirmación se comprueba contra el sistema en marcha.
- El banco de pruebas: unos 80 proyectos con inventario o receta, y el comparador.

## Qué nunca se ha probado

- Un LLM real, en ninguna etapa.
- Un proyecto propio del dueño (H10) y un cliente final.
- Lo que el usuario compra: que el asistente guíe bien. Se miden páginas y campos, que son un medio.

## Opciones

| Opción | A favor | En contra | Decisión |
| --- | --- | --- | --- |
| A. Seguir igual, ronda tras ronda | seguro y barato por paso | tres días de datos dicen que no sube lo suficiente | no |
| B. Encender el LLM y al dev, y dejar de escribir reglas | es el diseño original; el conocimiento de cada framework ya lo tiene un modelo | cuesta tokens del dev; hay que comprobar cada propuesta | **sí** |
| C. Limitarse a uno o dos frameworks | menos variedad | los fallos se reparten entre todos; se pierde mercado sin arreglar la causa | solo para el mensaje de la beta |
| D. Que el dev dé su sistema ya en marcha | elimina la construcción | escribiría en sus datos, y sin contenedor no hay réplica (ADR-004) | no como base; sí aceptar sus comandos |
| E. Reescribir en otro lenguaje o entrenar un modelo propio | ninguno para este problema | el 72 % del tiempo es esperar al navegador y a la aplicación | no |

## Propuesta: el modelo propone, el sandbox comprueba

1. **Construir.** La cascada fija hace un intento rápido. Si falla, un agente con herramientas (leer archivos, cambiar la
   receta, construir, ver el registro) repite hasta que la aplicación responda. Hoy solo contesta una vez por intento, con seis
   operaciones y sin poder leer el proyecto.
2. **El dev responde.** Bunji es para quien tiene el proyecto funcionando en su máquina: tres preguntas (cómo se arranca, con
   qué usuarios se entra, cómo se cargan los datos) valen más que cien reglas. La receta queda guardada.
3. **Entender las reglas y los permisos.** El modelo lee cada formulario con su controlador y cita la línea; la exploración lo
   comprueba. Lo no comprobado se marca así.
4. **Explorar por tareas.** Primero las 10 o 20 tareas que un cliente hace, de principio a fin; después, cobertura.
5. **Medir lo que importa.** Tareas que el asistente guía bien en una sesión limpia. Páginas y campos quedan como diagnóstico.

Las reglas ya escritas se quedan como atajo rápido y gratis. No se escriben más, salvo que ahorren tokens en casos frecuentes.

## El experimento que decide

Antes de cambiar código: repetir los 14 proyectos que se detuvieron pidiendo una respuesta al construir o arrancar, con la
versión que falló en su ronda cuando aún exista (6 y 7) y, si no, con la más antigua disponible, y un modelo de verdad
contestando las reparaciones.

| Resultado | Qué significa |
| --- | --- |
| Arrancan 10 o más | el diseño era correcto y la medición no: se sigue con B |
| Entre 5 y 9 | falta el agente con herramientas (punto 1) antes de juzgar |
| Menos de 5 | la construcción sin ayuda no es viable: el flujo asistido pasa a ser el camino principal |

Cuesta horas, no días.

## Límites que no van a desaparecer

- Un 100 % sin ayuda con cualquier proyecto no es alcanzable: el mejor sistema publicado que se consultó prepara el 81 % de
  los repositorios de Python de su prueba (Graph2Env). Con el dev respondiendo sí se puede acercar.
- Algunas aplicaciones dependen de servicios que no se pueden simular bien (videollamadas, pagos poco comunes).
- Sin un cliente real, el supuesto S1 (que esta ayuda vale la pena) sigue sin validarse.

# Resultado del experimento (2026-12-25)

14 proyectos detenidos en las rondas 4 a 7, con la versión de Bunji que falló en cada ronda, desde cero, hasta 5 reparaciones.
Las contestó un modelo aparte, que solo vio lo que Bunji envía.

| Medida | Resultado |
| --- | --- |
| Arrancan | 13 de 14, con 1 a 5 reparaciones |
| No arranca | `DigiTechHealth`: la red de la sesión no deja verificar la firma de Python 3.11.9 |
| De los 13, completan el recorrido | 10 |
| De los 13, entra algún usuario de prueba | 4 |
| De los 13, resultado bueno | 2 (`mood_opus`, `myStay`), y `flask-blog` con pocas reglas |

| Proyecto | Visitadas | Campos | Reglas | Qué lo frena después de arrancar |
| --- | --- | --- | --- | --- |
| mood_opus | 83 % | 90 % | 82 % | — |
| myStay | 89 % | 95 % | 84 % | — |
| flask-blog | 100 % | 100 % | 17 % | reglas |
| todo-rails-angular | 67 % | 82 % | 29 % | migraciones que abortan; sin datos |
| webauthn-with-devise | 62 % | 93 % | 75 % | nadie entra |
| tech-blog | 62 % | 0 % | — | nadie entra |
| wde-online-shop | 71 % | 0 % | — | nadie entra |
| AmmaPickles-Ecommerce | 24 % | 59 % | 50 % | nadie entra |
| PhoneCareHub | 19 % | 28 % | 25 % | nadie entra |
| incubator | 2 % | 97 % | 85 % | sin Redis; nadie entra |
| FitPlan, crud_application | — | — | — | falla la carga de datos |
| mini-digi | — | — | — | la exploración pierde el navegador (corregido después) |

**Lectura.** Encender la reparación resuelve la construcción. El freno pasa a ser dejar la aplicación **lista para usarse**: con
datos y con sus usuarios dentro. Es la misma clase de problema, resuelta hasta hoy también con reglas fijas, y también tiene
una comprobación objetiva: o el usuario entra, o no.

**Límites del experimento.** Un solo modelo contestó todo y recordó algún dato entre proyectos; varias reparaciones fueron a
tientas; las versiones antiguas no llevan los arreglos posteriores de usuarios, sesiones y exploración.

## Qué le faltó al modelo

El principio del error (Bunji envía el final), lo ya intentado, las variables que lee el código, la configuración de la base de
datos y los valores que Bunji pone por su cuenta. Además, un error de Bunji: añadir un paquete de Python que falta puede
subir otros que el proyecto fija.

## Plan propuesto

1. **Mejor contexto para reparar.** Lo de la lista anterior, y no llamar al modelo cuando el fallo es de la red.
2. **Agente «lista para usarse».** Un solo agente, desde construir hasta que cada rol entra y las listas tienen datos. Lee el
   proyecto, propone, Bunji ejecuta dentro del sandbox y comprueba. Requiere decisión del dueño: hoy el agente solo cambia la
   receta, y aquí propondría también órdenes que se ejecutan en el contenedor, sin Internet.
3. **Tres preguntas al dev** cuando el agente no llega, guardadas en la receta.
4. **Octava ronda a ciegas** con todo encendido, 10 proyectos nuevos. Meta: 8 de 10 con todos los roles dentro.
5. **Beta** con un LLM real y proyectos del dueño.
