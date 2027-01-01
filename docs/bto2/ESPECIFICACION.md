# Especificación de `bto/2`

Un `.bto` es el cerebro de un sistema web: un solo archivo con todo lo que Bunji sabe de él. Cada ejecución de Bunji genera uno nuevo y completo. Nada se actualiza sobre un archivo anterior.

Reemplaza al formato actual. No hay compatibilidad con él.

## Ejecución

1. El usuario enciende su sistema y entrega la dirección, los usuarios de prueba y la carpeta del código.
2. Si no puede encenderlo, Bunji lo intenta con sus recetas y, cuando fallan, con el LLM. Lo hace `bunji generate`; `bunji-brain` no.
3. Si tampoco arranca, el cerebro sale solo del código y `coverage` lo indica.
4. Bunji escribe el `.bto`. Con `--html` genera además la guía, leyendo solo el `.bto`.

Bunji no escribe en el sistema del usuario: después de iniciar sesión bloquea toda petición que no sea `GET` o `HEAD`. Iniciar sesión sí puede crear una sesión en su base. Un sistema que modifique datos al recibir un `GET` no queda protegido: Wagtail, por ejemplo, anota quién tiene abierta cada página. Conviene usar un entorno de prueba.

## Archivo

ZIP con JSON por líneas en UTF-8. Cualquier lenguaje puede leerlo y un LLM recibe texto directo.

| Ruta | Contenido |
| --- | --- |
| `manifest.json` | Formato, nombre, idioma, fuentes, cobertura, uso del LLM y huella SHA-256 de cada archivo |
| `map/<tipo>.jsonl` | Un dato por línea, ordenado por `id` |
| `captures/*.png` | Capturas de 1280 × 720 |

Los mismos datos deben producir los mismos bytes: orden fijo, sin fechas y con la hora del ZIP constante.

## Tipos de dato

Todos llevan `id`, `kind`, `status` y `src`.

| `kind` | Qué es | Campos propios |
| --- | --- | --- |
| `role` | Tipo de usuario | `name` |
| `screen` | Ventana | `route`, `title`, `guards`, `access` por rol, `purpose`, `shows` (títulos y columnas que se ven, solo los escritos en el código), `refuses` (mensajes que dio su formulario al rechazar un envío de prueba) |
| `state` | Modal o pestaña | `screen`, `type`, `title`, `opened_by` |
| `element` | Botón o enlace | `screen`, `state`, `type`, `name`, `goes_to`, `submits`, `fills` (campos que envía), `confirms`, `roles` |
| `field` | Campo | `screen`, `state`, `name`, `label`, `type`, `options` |
| `rule` | Validación | `field`, `type`, `value`, `value_app` si hay conflicto, `message` |
| `action` | Qué pasa al enviar | `method`, `route`, `guards`, `uses`, `codes`, `then`, `shown_in`, `purpose` |
| `task` | Tarea paso a paso | `title`, `role`, `roles`, `steps`, `checked`, `purpose` |

`access` dice qué pasó con cada rol: `yes`, `no` (rechazado o enviado al login) o `redirected` (enviado a otra pantalla: puede ser un rechazo o una pantalla que no es para quien ya entró).

El `id` sale del propio dato, por ejemplo `field:/clientes/nuevo#email`. Las partes variables de una ruta se escriben entre llaves. Un enlace o botón que se repite por cada registro se llama `(each record)`, para no guardar el dato del cliente.

`manifest.missing` dice en palabras lo que Bunji no pudo saber. La ausencia de un dato en el mapa no prueba que no exista.

## Origen y estado

`src` dice de dónde salió: `{"from":"code","ref":"lib/data.js:96"}`, `{"from":"app","capture":"…","box":[x,y,ancho,alto]}` o `{"from":"ai","model":"…"}`. Sin `src`, el archivo no es válido.

| `status` | Significa |
| --- | --- |
| `both` | Visto en el código y funcionando |
| `code` | Solo en el código |
| `app` | Solo funcionando |
| `ai` | Propuesto por el LLM |
| `conflict` | El código y la aplicación no coinciden; lo revisa el desarrollador |

## LLM

| Nivel (`--llm`) | Qué recibe |
| --- | --- |
| `none` (por defecto) | Nada |
| `map` | Nombres del mapa: pantallas, botones y campos |
| `code` | Además, las funciones que cambian algo (hasta 4000 bytes) y los fragmentos de cada hueco (hasta 2600). Se autoriza en cada ejecución |

- Con `map` solo escribe textos (`purpose`) para datos que ya existen.
- Con `code` también rellena huecos: reglas y permisos que Bunji vio y no supo explicar. Debe citar archivo y línea; Bunji comprueba que esa línea se envió y que el campo, el valor y el mensaje están al lado. Lo aceptado queda con estado `ai`.
- Nunca crea pantallas, campos ni pasos.
- `--llm-files CARPETA` pregunta por archivos, para que responda otro agente en lugar de una API.
- Los pasos de cada tarea los calcula Bunji con el camino más corto del mapa.
- Lo que propone sobre algo inexistente se descarta y queda en `manifest.llm.rejected`.
- `--llm-dry-run` escribe en un archivo lo que recibiría, sin enviar nada.
- Nunca recibe capturas, datos del sistema ni contraseñas. Con `code` recibe el texto de esas funciones tal como está, así que un secreto escrito dentro de una de ellas también iría.
- Un texto de la IA no se puede comprobar solo: va marcado `ai` y lo revisa el desarrollador.

## Datos personales

- El título de una ficha se descarta si cambia de un registro a otro, porque suele ser el nombre de una persona.
- Las capturas difuminan las celdas de las tablas, las listas de datos y los valores escritos. Otros textos, como el nombre del usuario en la cabecera, siguen visibles. `--full-captures` no difumina nada.
- Las contraseñas nunca se guardan.

## Guía HTML

- Es un solo archivo, se abre sin internet y responde «No lo sé» cuando el cerebro no tiene el dato.
- Sin LLM funciona como buscador guiado.
- Para conversar con un LLM hace falta un servidor intermedio o la clave de quien la usa. La clave del desarrollador no debe ir dentro del HTML, porque cualquiera podría copiarla.

## Cobertura de tecnologías

- **Aplicación encendida:** un solo explorador para todas, porque trabaja sobre el navegador.
- **Código:** un lector por familia, con la misma salida.
- **Sin lector:** el cerebro sale de la aplicación, con los datos en `app`.

| Familia | Medida con inventario | Solo probada |
| --- | --- | --- |
| Flask, Django, Laravel, Express, Spring, Rails, Gin | Sí | |
| FastAPI, NestJS, Echo, Fiber, Chi | | Sin proyecto real |
| Next, React Router | | Con proyectos sin inventario |
| Nuxt, SvelteKit, Astro, Vue Router, Angular, PHP sin framework | | Sin proyecto real |
| ASP.NET, Symfony, CodeIgniter, Phoenix | No hay lector | |

## Validez

Un archivo es válido si las huellas coinciden, no hay `id` repetidos, todo tiene origen y estado, las referencias existen y cada tarea se puede recorrer. `bto.py validar` lo comprueba.
