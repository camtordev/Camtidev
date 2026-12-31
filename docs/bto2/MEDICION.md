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
