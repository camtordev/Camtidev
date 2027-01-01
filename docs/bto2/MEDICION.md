# Medición del lector de código (2026-12-30)

Solo código: sin instalar, sin arrancar y sin LLM. Referencia: los 25 inventarios de `docs/cerebros/herramientas/inventarios/`.
Se repite con `herramientas/medir.py inventario.json cerebro.bto …`.

## Cómo se hizo

- **Desarrollo:** 12 proyectos, mirados para escribir los lectores.
- **Reserva:** 13 proyectos, medidos una sola vez a ciegas y corregidos después.
- El inventario describe el commit de su fecha; aquí se clonó la versión de hoy.

## Resultado

| | Pantallas halladas | Pantallas ciertas | Campos hallados | Campos ciertos | Obligatorio | Reglas | Permisos |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Reserva, **a ciegas** | 89 % (197/220) | 94 % (197/208) | 72 % (296/406) | 90 % (296/327) | 92 % (275/296) | 76 % (172/224) | 66 % (84/127) |
| Reserva, después de corregir | 99 % (219/220) | 97 % (219/225) | 93 % (381/406) | 95 % (381/398) | 92 % (351/381) | 81 % (250/308) | 67 % (90/133) |
| Desarrollo | 100 % (207/207) | 98 % (207/210) | 99 % (336/337) | 94 % (336/354) | 96 % (323/336) | 86 % (261/301) | 98 % (90/91) |

**La fila que predice un proyecto nuevo es la primera.** Las otras dos están ajustadas con esos mismos proyectos.
«Reglas» y «obligatorio» cuentan solo los campos hallados.

40 de los 43 permisos que faltan en la reserva son de un proyecto que decide el acceso en un middleware
(`student-management-using-django`). El cerebro lo dice en `missing`; con la aplicación encendida, el acceso se comprueba.

## Muestra leída a mano

Los 16 proyectos de la tanda 4 que Bunji no pudo arrancar dan 409 pantallas en 3,4 s. No tienen inventario, así que se tomaron
muestras al azar y se leyó la línea citada de cada afirmación. La leyó quien escribió el código, no una persona independiente.

| Muestra | Correctas | Errores que se corrigieron después |
| --- | --- | --- |
| 1: 70 pantallas, campos y reglas | 68 (97 %) | Nombre recortado; lista leída como longitud |
| 2: 94, repartidas por proyecto | 87 (93 %) | Campos ocultos; dos sistemas con la misma ruta |
| 3: 96, con enlaces y acciones | 89 (93 %) | Envíos de formularios hechos por un script |

Después de corregir la tercera no se tomó otra muestra. **El 98 % de acierto no está demostrado.**

## Aplicación encendida

| Sistema | Pantallas | Tiempo | Datos después |
| --- | --- | --- | --- |
| F-DEMO, 2 roles | 7 de 7, las 7 vistas también en el código | 12 s | En memoria; no se midió |
| Django admin | 12 | 24 s | Iguales, salvo la sesión y el último acceso |
| Wagtail, límite de 60 | 41 | 174 s | 19 filas nuevas en `wagtailadmin_editingsession`: Wagtail las escribe al abrir una página |

Dos ejecuciones de F-DEMO dieron archivos idénticos byte a byte. No se probó ninguna aplicación de cliente (React, Vue o Angular)
encendida, ni un LLM real: el conducto se probó con uno simulado.

## Estructura de la BD e IA en los huecos (2026-12-30)

Sobre los 13 proyectos de reserva, que ya no son ciegos para Bunji. La IA fue Claude Haiku haciendo de API por archivos: recibió solo
las preguntas de Bunji, no los inventarios. No se le preguntaron 21 formularios de `student-management-using-django`.

| | Reglas halladas | Reglas ciertas | Permisos |
| --- | --- | --- | --- |
| Antes | 81 % (250/308) | 91 % (257/280) | 67 % (90/133) |
| Con estructura de la BD | 82 % (254/308) | 91 % (261/286) | 67 % (90/133) |
| Con IA en los huecos | 83 % (258/308) | 90 % (265/294) | 95 % (127/133) |

- **Los 37 permisos ganados son de un solo proyecto**, con un middleware. No predicen otros.
- La IA dio 29 propuestas: Bunji aceptó 21 y rechazó 8.
- Una propuesta aceptada era falsa: pedía permiso para la pantalla de login. Se añadió una comprobación que la deja sin aclarar, y con
  ella 3 pantallas de inicio que sí lo piden.
- «Reglas ciertas» es un mínimo: el inventario omite límites que sí están en la BD, y esos cuentan como error.
- No se midió conectarse a una base de datos: solo se lee la estructura escrita en el código.

## Con la aplicación encendida (2026-12-30)

`student-management`, `microblog`, `django-locallibrary` y `simple-django-login`, en copias con SQLite y datos inventados. Sin IA.
Se repite con `herramientas/confirmado.py`.

| | Pantallas | Campos | Reglas |
| --- | --- | --- | --- |
| Halladas, solo código | 111/111 | 183/190 | 104/121 (86 %) |
| Halladas, código y aplicación | 111/111 | 189/190 | 116/123 (94 %) |

| Lo que afirma el cerebro | Pantallas | Campos | Reglas | Total |
| --- | --- | --- | --- | --- |
| **Confirmado** (`both`) | 98/98 | 164/164 | 167/171 | **429/433 (99,1 %)** |
| Solo código (`code`) | 13/17 | 19/20 | 85/98 | 117/135 (87 %) |

- La cota inferior del total confirmado, con 95 % de confianza, es 97,9 %, y supone afirmaciones independientes, que no lo son:
  vienen de 4 proyectos. **Es una señal buena, no una demostración del 98 %.**
- Los 4 proyectos ya se habían usado para corregir, y todos son Flask o Django sobre SQLite.
- Los 4 fallos confirmados son la foto de perfil obligatoria. La pantalla la exige porque el usuario de prueba no tiene foto; el
  inventario dice que es opcional.
- «Obligatorio» cuenta aquí como regla, y en las tablas anteriores va aparte.
- 51 pantallas solo de la aplicación no están en los inventarios: son del panel `/admin/` de Django.
- Acceso real por rol: 285/297 coinciden. Las otras 12 son redirecciones: 11, páginas para visitantes abiertas con sesión iniciada, y
  1, un buscador sin texto. El cerebro ahora dice `redirected`, no «no».
- Los registros de los servidores solo muestran el envío del login. Duración: entre 16 y 262 s.

## Prueba ciega con 5 proyectos nuevos (2026-12-30)

`spring-petclinic`, `writebook` (Rails), `workopia-laravel`, `todos-express-password` y `react-crash-2024`. Se congeló el programa
antes de elegirlos, y se eligieron por tecnología y por si parecían poder encenderse. Tres agentes (Claude Sonnet) escribieron las
respuestas desde el código, sin acceso a Bunji: están en `inventarios-ciegos/`. Se midió una vez y después se corrigió.

| Solo código, 5 proyectos | Pantallas halladas | Pantallas ciertas | Campos hallados | Campos ciertos | Reglas halladas | Permisos |
| --- | --- | --- | --- | --- | --- | --- |
| **A ciegas** | 89 % (49/55) | 92 % (49/53) | **38 % (69/178)** | 93 % (69/74) | 36 % (12/33) | 50 % (9/18) |
| Después de corregir | 90 % (50/55) | 92 % (50/54) | 77 % (138/178) | 95 % (138/144) | 61 % (49/80) | 100 % (18/18) |

| Aplicación encendida, 3 proyectos | Pantallas halladas | Campos hallados | Reglas halladas | Confirmado que es cierto |
| --- | --- | --- | --- | --- |
| **A ciegas** | 20/20 | 94 % (80/85) | 20 % (7/35) | **65 de 65** |
| Después de corregir | 20/20 | 85/85 | 83 % (30/36) | 117 de 117 |

- A ciegas, lo visto solo en pantalla también acertó: 54 de 54. En total, 119 de 119.
- **El 98 % no queda demostrado.** Con 65 aciertos sin fallos, el mínimo con 95 % de confianza es 95,5 %; con 119, 97,5 %. Hacen
  falta 149, y de más proyectos, porque las afirmaciones de un mismo proyecto no son independientes.
- Petclinic y Writebook no se pudieron encender: la red de la sesión bloquea Maven Central y RubyGems.
- Las respuestas las escribió una IA. No las revisó una persona.
- Causas corregidas: componentes Blade propios, fragmentos de Thymeleaf con parámetros, herencia de clases en Java, permisos en un
  concern de Rails, y reglas del servidor que no llegaban a los campos vistos en pantalla.
- Sigue flojo Rails con componentes propios (Writebook: 47 % de los campos).
- Estos 5 proyectos ya no sirven para otra prueba ciega.

## Proyectos reales encendidos por Bunji, sin modelo (2026-12-31)

Nueve proyectos con inventario, encendidos en el sandbox: `microblog`, `hotelhub`, `ResQ`, `warehouse`, `pingcrm`, `school-management`,
`PhoneCareHub`, `fredbet` y `shopline`. **No es una prueba ciega:** ya se sabía que arrancan, y las correcciones salieron de ellos.

| Código y aplicación | Pantallas halladas | Campos hallados | Campos ciertos | Reglas halladas | Permisos |
| --- | --- | --- | --- | --- | --- |
| Primera pasada | 93 % (228/246) | 92 % (416/454) | 83 % (416/503) | 50 % (159/317) | 74 % (111/151) |
| Con las correcciones | 96 % (236/246) | 93 % (420/454) | 85 % (420/495) | 53 % (169/317) | 99 % (157/159) |

- Los nueve terminan; 208 de sus pantallas quedan confirmadas (`both`). Tres se midieron con la visita de la primera pasada y el lector final.
- Muchos «campos de más» son buscadores y filtros que están en la pantalla y el inventario no anota.
- Después se añadieron `TestVault` (68 → 100 % de pantallas) y `RecipeGeneratorWeb` (el usuario que no entraba ya entra).
- Tiempo: de 1,5 a 11 minutos. La visita de `school-management` bajó de 533 a 370 s en total, y `pingcrm`, de 242 a 79 s.

Solo código, en los 100 proyectos con inventario, antes y después: pantallas 84 → 85 %, campos 66 → 67 %, reglas 43 → 43 %, permisos
82 → 91 %. Ningún proyecto pierde pantallas, campos ni permisos. Lo más flojo es Laravel (21 proyectos: 48 % de campos) y Next.js (44 %).

### Lo confirmado (`both`), en los once proyectos

| | Pantallas | Campos | Reglas | Total |
| --- | --- | --- | --- | --- |
| Confirmado que es cierto | 241/242 | 379/386 | 193/194 | **813/822 (98,9 %)** |
| Visto solo en el código | 31/39 | 109/122 | 227/277 | 367/438 (84 %) |

Se repite con `herramientas/confirmado.py`. Los proyectos ya se habían usado para corregir, así que no demuestra el 98 % en uno nuevo.

### Pendiente

- Reglas: 53 %. Las que faltan son sobre todo de Rails, PHP sin framework y Next.js.
- `fredbet`: tres de sus cuatro usuarios no existen en su base interna, así que no entran. Ya se conocía.
- Angular no se ha probado encendido.

## Con el modelo completando huecos (2026-12-31)

`shopline`, `fredbet`, `warehouse`, `pingcrm` y `PhoneCareHub`, encendidos. De modelo hizo un agente con Claude Haiku: vio solo las 74 preguntas de
Bunji, no los inventarios ni los proyectos.

| Cinco proyectos | Reglas halladas | Reglas ciertas |
| --- | --- | --- |
| Sin modelo | 45 % (110/243) | 76 % (110/144) |
| Con modelo | 54 % (131/243) | 79 % (131/165) |

- Aceptadas 72 propuestas y rechazadas 18. En `warehouse`, los campos obligatorios bien marcados pasan de 6 a 43 de 47 (van aparte de «reglas»).
- Lo que más subió fue enviar el código correcto: la clase del modelo, el esquema y la pantalla, hasta 9 KB por pregunta.
- La comprobación ahora compara por significado (`3.megabytes` prueba 3145728). Antes rechazaba propuestas ciertas.
- Coste: unos 620 KB de preguntas para los cinco. Las respuestas se guardan, así que repetir no vuelve a preguntar.
- No es una prueba ciega ni un modelo por API.

## El asistente (2026-12-31)

40 preguntas de cliente en español sobre `school-management`, `warehouse`, `hotelhub` y `pingcrm`, con interfaz en inglés. Las escribió un agente desde
el código y los inventarios, sin ver los cerebros: `herramientas/examen-asistente.json`. De modelo hizo otro agente, Claude Haiku. Las corregí yo, no
una persona independiente.

| | Bien |
| --- | --- |
| Sin modelo | 1 de 32 con respuesta; a casi todo contesta «no lo sé» |
| Con modelo | 32 de 40, y 8 de 8 de las que no tienen respuesta |
| Con modelo, tras corregir lo que mostró | 35 de 40, y una más a medias |

La última fila repite las 8 falladas y 8 de control, no las 40. Unos 2.300 tokens por pregunta.

Lo que faltaba y ya está: lo que muestra cada pantalla (`shows`), los botones que son solo un icono, las órdenes que da un enlace (borrar) y qué
significa «redirigido». Lo que falta: que un cuarto no se reserva si se cruzan las fechas, qué archivos se aceptan, un nombre repetido, dónde salen las
notas y el botón de restaurar, que solo aparece en un registro borrado. Tres de las cinco se verían enviando el formulario en una copia.

## Enviar los formularios de la copia (2027-01-01)

Cuando Bunji enciende su copia, la etapa `forms` envía cada formulario vacío, con valores malos, con buenos y otra vez iguales; después restaura la
base. Con `--app` no existe: nunca se escribe en la aplicación del dev. Dura como mucho 8 minutos.

| Reglas de validación encontradas | Antes | Ahora |
| --- | --- | --- |
| `school-management` (Laravel) | 77 % | 88 % |
| `warehouse` (PHP) | 1 de 11 | 2 de 11 |
| `shopline` (Rails) | 8 % | 13 % |
| `hotelhub` (Django) | 85 % | 85 % |

Ese porcentaje no cuenta los obligatorios, que es donde más se gana: `warehouse` pasa de 0 a 22 con su mensaje real. Tampoco los rechazos que no nombran
una regla, como la habitación ya reservada. Parte de las reglas de estado y de un valor por usuario sigue sin verse. Coste: `generate` tarda de 1 a 5 minutos más.

El examen del asistente pasa de 35 a 38 de 40: se repitieron las falladas y unos controles, no las 40. Faltan los tipos de foto que admite `warehouse` (su
mensaje no los dice) y restaurar una empresa borrada en `pingcrm`, cuyo botón solo existe en un registro borrado.
