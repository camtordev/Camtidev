# Módulo: Ejecución (sandbox)

**Responsabilidad:** levantar el sistema completo en contenedores aislados y producir una receta reproducible. **Paso:** 5. **Depende de:** ingesta, análisis (detección de stack), datos ficticios, simuladores, pasarela LLM.

### Diseño de procesos y frontend (RP-02 y RP-03, aprobados)

**Procesos en segundo plano (RP-02):** se levantan los procesos reales, no se fuerza el modo síncrono. Se detectan en este orden: `Procfile`, servicios del compose, y comandos conocidos que declara cada adaptador de framework (por ejemplo, en Laravel `queue:work` si la cola no es síncrona). Para las tareas programadas, la receta declara el comando del planificador (en Laravel, `php artisan schedule:run`) y Bunji lo ejecuta dentro del contenedor en cada tick de su reloj controlable de Go; no se controla la hora del contenedor (D-05). En frameworks que los ejecutan dentro del mismo proceso, como Spring con `@Scheduled`, no se agrega nada. Lo que no se pueda determinar se reporta para que el dev lo declare en el archivo de configuración. Los servidores de WebSocket independientes se tratan igual, y el servidor de réplica debe soportar la actualización a WebSocket en su proxy inverso.

**Frontend (RP-03):** el frontend se recompila para usar el **mismo origen** que la réplica, y un proxy inverso enruta las rutas de la API hacia el backend, lo que elimina CORS. La variable de la API (por ejemplo `VITE_*` o `REACT_APP_*`) se detecta en `.env.example` y en su uso dentro del código. Si la URL está escrita directamente en el código, se reemplaza el origen en los archivos compilados y se avisa al dev en la revisión.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-EJE-01 | `execution` | `docker compose` con el archivo original más un archivo de sobrescritura generado (red interna, proxy, límites), sin tocar el original |
| HU-EJE-02 | `execution` | CLI de Railpack en versión fija para el plan y la construcción con el BuildKit de Docker; servicios con imágenes oficiales por digest |
| HU-EJE-03 | `execution`, `llm` | Bucle con límites; el LLM solo puede modificar archivos de receta, validado por lista de rutas permitidas |
| HU-EJE-04 | `execution`, `cli` | Preguntas tipadas (variable, versión, comando); en modo no interactivo se serializan al JSON y la CLI sale con código 2 |
| HU-EJE-05 | `execution` | `recipe.yml` validado con su esquema; hash de lockfiles para invalidarla |
| HU-EJE-06 | `execution` | Entorno generado desde `.env.example` con claves aleatorias criptográficas; verificación HTTP con reintentos y tiempo límite; logs de contenedores por la API de Docker |
| HU-EJE-07 | `execution`, `adapters/` | Lectura de `Procfile`, servicios del compose y comandos declarados por el adaptador; el comando del planificador de la receta se invoca en cada tick del reloj controlable de Go |
| HU-EJE-08 | `execution`, `adapters/` | Variable de la API detectada por el adaptador del frontend; construcción con un valor de mismo origen; reemplazo en los archivos compilados como respaldo |
| HU-EJE-09 | `execution` | Red de Docker con `internal: true` y el proxy como única salida; límites de memoria, CPU y procesos; limpieza por etiquetas `bunji.run=<id>` |

### HU-EJE-01 · Usar la configuración de contenedores del proyecto (MVP)

Como dev, quiero que si mi proyecto ya trae `docker-compose.yml` o `devcontainer.json` se use tal cual, para no rehacer lo que ya funciona.

- **CA-EJE-01.1** Dado un compose funcional, cuando se ejecuta, entonces se levanta sin modificar el archivo original.
- **CA-EJE-01.2** Dado el compose, cuando se levanta, entonces se identifican el servicio web y su puerto.
- **CA-EJE-01.3** Dado que el compose falla, cuando ocurre, entonces se registra el error y se pasa al siguiente paso de la cascada.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-01.1 | 01.1 | I | F-CMP | Sistema responde; hash del compose original sin cambios |
| T-EJE-01.2 | 01.2 | I | F-CMP con dos servicios | Servicio web y puerto correctos en la receta |
| T-EJE-01.3 | 01.3 | I | F-CMP con imagen inexistente | Error registrado; se intenta Railpack |

### HU-EJE-02 · Construcción automática con Railpack (MVP)

Como dev, quiero que un proyecto sin contenedores se construya automáticamente, para no escribir Dockerfiles.

- **CA-EJE-02.1** Dado un componente detectado, cuando se ejecuta, entonces se genera y construye su imagen con Railpack.
- **CA-EJE-02.2** Dado una base de datos u otro servicio detectado, cuando se ejecuta, entonces se levanta en la misma red aislada.
- **CA-EJE-02.3** Dado varios componentes, cuando se levantan, entonces pueden comunicarse entre sí.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-02.1 | 02.1 | I | F-LAR | Imagen construida; contenedor corre |
| T-EJE-02.2 | 02.2 | I | F-LAR | Contenedor de base de datos activo y accesible desde la app |
| T-EJE-02.3 | 02.3 | I | F-RS | El frontend obtiene respuesta del backend |

### HU-EJE-03 · Agente de reparación (MVP)

Como dev, quiero que un agente corrija los fallos de construcción leyendo los errores, para levantar proyectos que la cascada no resuelve sola.

- **CA-EJE-03.1** Dado un fallo de construcción, cuando interviene el agente, entonces itera construir, leer el error y corregir, hasta éxito o límite.
- **CA-EJE-03.2** Dado los límites de iteraciones y de tokens, cuando se alcanzan, entonces se detiene y pasa al flujo asistido.
- **CA-EJE-03.3** Dado cualquier corrección, cuando se aplica, entonces solo modifica archivos de la receta, nunca el código fuente del proyecto.
- **CA-EJE-03.4** Dado cada iteración, cuando ocurre, entonces queda registrada con el error y el cambio aplicado.
- Nota (D-25): el agente también lee la copia del proyecto, y con la aplicación en marcha propone órdenes que se ejecutan dentro de su contenedor, sin Internet. CA-EJE-03.3 sigue igual: el código fuente no se modifica.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-03.1 | 03.1 | I | Proyecto con una extensión de PHP faltante; LLM simulado que propone agregarla | Construcción exitosa en la segunda iteración |
| T-EJE-03.2 | 03.2 | I | Límite de 2 iteraciones; LLM simulado con correcciones inútiles | Exactamente 2 iteraciones; se inicia el flujo asistido |
| T-EJE-03.3 | 03.3 | I | LLM simulado que intenta editar un archivo fuente | Cambio rechazado; código fuente intacto |
| T-EJE-03.4 | 03.4 | U | Ejecutar T-EJE-03.1 | Registro con error y cambio de cada iteración |

### HU-EJE-04 · Flujo asistido (MVP)

Como dev, quiero que se me pregunte solo lo que la herramienta no puede deducir, para resolver fallos rápido.

- **CA-EJE-04.1** Dado un fallo no resuelto, cuando se detiene, entonces recibo una pregunta concreta junto con el error que la originó.
- **CA-EJE-04.2** Dado mi respuesta, cuando se reintenta, entonces queda en la receta y no se vuelve a preguntar.
- **CA-EJE-04.3** Dado el modo no interactivo, cuando se necesita una respuesta, entonces termina con código 2 y la pregunta en la salida JSON.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-04.1 | 04.1 | I | Proyecto que requiere una variable sin valor en `.env.example` | Pregunta nombra la variable e incluye el error |
| T-EJE-04.2 | 04.2 | I | Responder y repetir la ejecución | Segunda ejecución sin preguntas |
| T-EJE-04.3 | 04.3 | I | Mismo caso con `--json` sin terminal | Código 2; pregunta en el JSON |

### HU-EJE-05 · Receta reproducible (MVP)

Como dev, quiero que lo resuelto se guarde como receta, para que la siguiente vez el sistema se levante sin repetir el trabajo.

- **CA-EJE-05.1** Dado un levantamiento exitoso, cuando termina, entonces se guarda la receta asociada a la clave de análisis.
- **CA-EJE-05.2** Dado una receta válida y archivos de dependencias sin cambios, cuando se vuelve a ejecutar, entonces se usa sin llamar al LLM.
- **CA-EJE-05.3** Dado un cambio en un archivo de dependencias, cuando se ejecuta, entonces la receta se revalida.
- **CA-EJE-05.4** Dado la receta, cuando el dev la edita, entonces sus cambios se respetan en la siguiente ejecución.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-05.1 | 05.1 | I | F-LAR | Receta guardada con la clave |
| T-EJE-05.2 | 05.2 | I | Segunda ejecución igual | 0 llamadas al LLM simulado |
| T-EJE-05.3 | 05.3 | I | Cambiar `composer.lock` | Revalidación registrada |
| T-EJE-05.4 | 05.4 | I | Cambiar un puerto en la receta | El sistema se levanta en ese puerto |

### HU-EJE-06 · Entorno seguro y verificación de salud (MVP)

Como dev, quiero que el entorno se configure con valores seguros y que se confirme que el sistema realmente arrancó, para no explorar un sistema caído.

- **CA-EJE-06.1** Dado `.env.example`, cuando se prepara el entorno, entonces se genera un entorno con credenciales del sandbox, claves de aplicación nuevas y el correo apuntando al capturador.
  > **D-23 (2026-12-25), servicio añadido:** si el proyecto declara que usa Redis (una dependencia, lo que guarda en él su
  > `.env.example` o su compose), el sandbox levanta uno vacío, sin puertos publicados ni contraseña, y el entorno apunta a él. En
  > Node y Python, también lo que el código abre en `localhost:6379`.
- **CA-EJE-06.2** Dado el sistema levantado, cuando se verifica, entonces se considera activo solo si la ruta de salud (por defecto `/`, configurable) responde sin error 5xx dentro del tiempo límite.
- **CA-EJE-06.3** Dado que no arranca, cuando se agota el tiempo, entonces se guardan los logs de todos los contenedores y se reporta.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-06.1 | 06.1 | I | F-LAR | Entorno generado con base del sandbox, `APP_KEY` nueva y correo al capturador |
| T-EJE-06.2 | 06.2 | I | F-LAR | Estado `activo` solo tras respuesta válida |
| T-EJE-06.3 | 06.3 | I | F-INC con el arranque roto | Logs guardados; código de salida 2 |

### HU-EJE-07 · Procesos en segundo plano (MVP)

Como dev, quiero que también corran colas y tareas programadas, para que los flujos que dependen de ellas funcionen. *Diseño aprobado en RP-02.*

- **CA-EJE-07.1** Dado colas detectadas, cuando se levanta el sistema, entonces sus procesos consumidores corren.
- **CA-EJE-07.2** Dado tareas programadas detectadas, cuando se levanta, entonces su planificador corre.
- **CA-EJE-07.3** Dado procesos que no se pueden determinar con certeza, cuando se analiza, entonces se reportan al dev para que los declare.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-07.1 | 07.1 | I | F-LAR: despachar el trabajo de la cola | El trabajo se procesa |
| T-EJE-07.2 | 07.2 | I | F-LAR; se avanza 1 minuto el reloj controlable | Bunji invoca `schedule:run` y la tarea cada-minuto deja su fila |
| T-EJE-07.3 | 07.3 | U | Proyecto con un worker de nombre no estándar | Aparece en el reporte para declarar |

### HU-EJE-08 · Frontend apuntando al sandbox (MVP)

Como dev, quiero que mi frontend se conecte al backend del sandbox, para que la réplica funcione aunque la URL de la API esté compilada. *Diseño aprobado en RP-03.*

- **CA-EJE-08.1** Dado una SPA con la URL de la API en una variable de compilación, cuando se construye, entonces apunta al backend del sandbox.
- **CA-EJE-08.2** Dado peticiones entre orígenes, cuando la SPA llama a la API, entonces no fallan por CORS.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-08.1 | 08.1 | I | F-RS | Las peticiones de la SPA llegan al backend del sandbox |
| T-EJE-08.2 | 08.2 | I | F-RS | 0 errores CORS en la consola del navegador |

- **CA-EJE-08.3** Dado una URL de la API escrita directamente en el código, cuando se construye, entonces se reemplaza el origen en los archivos compilados y el caso aparece en los pendientes de revisión.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-08.3 | 08.3 | I | Variante de F-RS con la URL de la API fija en el código | Peticiones al backend del sandbox; aviso en los pendientes de revisión |

### HU-EJE-09 · Aislamiento y recursos (MVP)

Como dev, quiero que el sistema corra aislado y con recursos acotados, para que no afecte mi máquina ni salga a internet.

- **CA-EJE-09.1** Dado el sandbox, cuando un contenedor intenta salir a internet, entonces solo puede hacerlo a través del proxy de simuladores.
- **CA-EJE-09.2** Dado límites de CPU y memoria configurados, cuando corre, entonces no se superan.
- **CA-EJE-09.3** Dado el fin de la ejecución, cuando termina, entonces se eliminan contenedores, redes y volúmenes temporales.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EJE-09.1 | 09.1 | I | Desde un contenedor, petición directa a una IP externa | Bloqueada; solo el proxy recibe tráfico |
| T-EJE-09.2 | 09.2 | I | Límite de 512 MB y un proceso que consume más | El contenedor se limita o termina; el host no se ve afectado |
| T-EJE-09.3 | 09.3 | I | Ejecución completa sobre F-LAR | 0 contenedores, redes o volúmenes temporales restantes |
