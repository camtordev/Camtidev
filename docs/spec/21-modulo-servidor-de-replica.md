# Módulo: Servidor de réplica

**Responsabilidad:** atender a los clientes finales con sesiones aisladas sobre el sistema real, inyectar el widget del agente y administrar recursos. **Pasos:** 14, 15, 17. **Depende de:** empaquetado, datos ficticios (plantilla), modelo del sistema.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-REP-01 a HU-REP-03 | `replica`, `dbclone`, `manifest` | Sesión = contenedor de la app + base clonada con `internal/dbclone` (nunca con `seed`), creados a través del proxy del socket; manifiesto verificado al arrancar con `internal/manifest` (D-01); cookie de sesión firmada; estado en SQLite (`modernc.org/sqlite`) |
| HU-REP-04 | `replica` | El selector de rol vuelve a iniciar sesión en la app con el usuario de prueba del rol elegido |
| HU-REP-05, HU-REP-06 | `replica` | Contador de sesiones con cola; tarea periódica que apaga sesiones inactivas y elimina su base |
| HU-REP-07, HU-REP-08 | `replica`, `i18n`, `web/widget` | Textos es/en con `internal/i18n` (D-01);  `httputil.ReverseProxy` hacia el contenedor de la sesión; inyección del widget y de los indicadores en respuestas HTML con `ModifyResponse`; soporte de WebSocket del propio proxy |
| HU-REP-09 | `replica` | Reescritura de cabeceras `Location` hacia hosts de autenticación del catálogo |
| HU-REP-10 | `replica` | Token en el enlace canjeado por cookie; tokens y revocaciones en SQLite; límite de tasa por token con `golang.org/x/time/rate` |
| HU-REP-11 | `replica`, `pack` | wollomatic/socket-proxy con lista blanca; `HostConfig` con `no-new-privileges`, `CapDrop: ALL`, límites de memoria, CPU y procesos, red interna y `Runtime: runsc` si gVisor está configurado |

### HU-REP-01 · Abrir la réplica desde un enlace (MVP)

Como cliente final, quiero abrir la réplica desde un enlace, para usarla sin instalar nada. *Acceso definido en ADR-012.*

- **CA-REP-01.1** Dado el enlace, cuando lo abro, entonces se crea mi sesión con su propia base clonada y entro con la sesión ya iniciada en el rol por defecto.
- **CA-REP-01.2** Dado que la sesión se está preparando, cuando espero, entonces veo un indicador de carga.
- **CA-REP-01.3** Dado la sesión lista, cuando entro, entonces el tiempo de preparación queda registrado (umbral pendiente: RP-09).

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-01.1 | 01.1 | A | Paquete de F-LAR desplegado | Sesión con base propia |
| T-REP-01.2 | 01.2 | A | Clonación demorada artificialmente | Indicador visible durante la espera |
| T-REP-01.3 | 01.3 | I | 10 sesiones | 10 tiempos registrados |

### HU-REP-02 · Aislamiento entre sesiones (MVP)

Como cliente final, quiero que mis acciones no afecten a nadie, para practicar sin miedo.

- **CA-REP-02.1** Dado cambios en mi sesión, cuando otro usuario abre la suya, entonces no los ve.
- **CA-REP-02.2** Dado dos sesiones simultáneas, cuando operan a la vez, entonces sus datos, cookies y archivos subidos están separados.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-02.1 | 02.1 | A | Sesión A crea un cliente; luego se abre la sesión B | B no ve el cliente |
| T-REP-02.2 | 02.2 | A | A y B suben archivos con el mismo nombre | Cada una ve solo el suyo |

### HU-REP-03 · Reiniciar mi sesión (MVP)

Como cliente final, quiero volver al estado inicial cuando quiera, para practicar de nuevo desde cero.

- **CA-REP-03.1** Dado mi sesión con cambios, cuando pido reiniciar, entonces recibo una base nueva desde la plantilla y vuelvo a la pantalla inicial.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-03.1 | 03.1 | A | Crear un cliente y reiniciar | El cliente ya no existe; datos iguales a la plantilla |

### HU-REP-04 · Ver el sistema con distintos roles (MVP)

Como cliente final, quiero ver el sistema como cada perfil de usuario, para entender qué puede hacer cada uno en mi organización.

- **CA-REP-04.1** Dado varios roles, cuando abro el selector, entonces aparecen todos los roles publicados.
- **CA-REP-04.2** Dado que elijo un rol, cuando cambio, entonces la sesión continúa autenticada con ese rol.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-04.1 | 04.1 | A | F-LAR con 2 roles | 2 roles en el selector |
| T-REP-04.2 | 04.2 | A | Cambiar al rol sin permisos de administrador | La ruta de administrador queda denegada |

### HU-REP-05 · Sesiones simultáneas acotadas (MVP)

Como dev, quiero un máximo de sesiones simultáneas, para que el servidor no se sature.

- **CA-REP-05.1** Dado el máximo alcanzado, cuando llega un cliente nuevo, entonces ve un mensaje de espera y entra cuando se libera un lugar.
- **CA-REP-05.2** Dado el máximo alcanzado, cuando llegan más clientes, entonces las sesiones activas no se degradan.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-05.1 | 05.1 | A | Máximo 1; abrir 2 y cerrar la primera | La segunda espera y luego entra |
| T-REP-05.2 | 05.2 | I | Máximo 2; 10 intentos | Las 2 activas responden dentro de su tiempo normal |

### HU-REP-06 · Inactividad y recursos (MVP)

Como dev, quiero que las sesiones inactivas liberen recursos, para mantener bajo el costo. *Comportamiento al volver definido en ADR-013.*

- **CA-REP-06.1** Dado el tiempo de inactividad configurado, cuando se cumple, entonces la sesión se apaga y libera recursos.
- **CA-REP-06.2** Dado que el cliente vuelve tras el apagado, cuando entra, entonces se le informa que su sesión se reinició y recibe una base nueva desde la plantilla.
- **CA-REP-06.3** Dado el cierre de una sesión, cuando termina, entonces su base clonada se elimina.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-06.1 | 06.1 | I | Reloj controlable; inactividad de 10 minutos | Sesión apagada al minuto 10 |
| T-REP-06.2 | 06.2 | A | Volver después del apagado | Mensaje visible |
| T-REP-06.3 | 06.3 | I | Cerrar una sesión | Su base ya no existe |

### HU-REP-07 · Indicadores de demostración (MVP)

Como cliente final, quiero saber que estoy en una demostración y qué partes están simuladas o en desarrollo, para no confundirlas con el sistema real.

- **CA-REP-07.1** Dado cualquier pantalla, cuando la veo, entonces hay un indicador permanente de entorno de demostración con datos ficticios.
- **CA-REP-07.2** Dado una integración simulada o no disponible, cuando la uso, entonces se me indica.
- **CA-REP-07.3** Dado una pantalla con advertencia o en desarrollo, cuando la abro, entonces veo su mensaje.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-07.1 | 07.1 | A | Recorrer 5 pantallas de F-LAR | Indicador presente en las 5 |
| T-REP-07.2 | 07.2 | A | F-EXT: usar el pago | Aviso de simulación visible |
| T-REP-07.3 | 07.3 | A | Pantalla marcada en revisión | Mensaje visible |

### HU-REP-08 · Widget del agente sin tocar el código (MVP)

Como dev, quiero que el agente aparezca en todas las pantallas sin modificar mi código, para no mantener una versión especial de mi sistema.

- **CA-REP-08.1** Dado cualquier página de la réplica, cuando se carga, entonces el widget del agente está presente, inyectado por el servidor de réplica.
- **CA-REP-08.2** Dado el widget, cuando se carga, entonces no introduce errores en la consola ni altera el funcionamiento de la página.
- **CA-REP-08.3** Dado el widget, cuando el cliente lo minimiza, entonces queda minimizado al navegar.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-08.1 | 08.1 | A | F-LAR y F-RS | Widget presente en todas las pantallas recorridas |
| T-REP-08.2 | 08.2 | A | Comparar errores de consola con y sin widget | Mismo conjunto de errores |
| T-REP-08.3 | 08.3 | A | Minimizar y navegar a otra pantalla | Sigue minimizado |

### HU-REP-09 · Autenticación externa dentro de la réplica (MVP)

Como cliente final, quiero que el inicio de sesión con un proveedor externo funcione en la réplica, para no salir nunca al proveedor real.

- **CA-REP-09.1** Dado una redirección hacia un proveedor de autenticación del catálogo, cuando ocurre en la réplica, entonces el servidor de réplica la reescribe hacia el simulador que él sirve.
- **CA-REP-09.2** Dado el flujo completo, cuando termino, entonces mi navegador no hizo ninguna petición al proveedor real.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-09.1 | 09.1 | A | Paquete de F-OAU desplegado; cerrar sesión e iniciar con Google | La redirección apunta al dominio de la réplica |
| T-REP-09.2 | 09.2 | A | Mismo caso registrando el tráfico del navegador | 0 peticiones a dominios de Google |

### HU-REP-10 · Acceso con token (MVP)

Como dev, quiero que solo mis clientes con su enlace puedan abrir la réplica, para proteger mis recursos y la estructura de mi sistema (ADR-027).

- **CA-REP-10.1** Dado un enlace sin token o con un token inválido, cuando se abre, entonces responde 403 y no se crea sesión.
- **CA-REP-10.2** Dado un token revocado, cuando se usa, entonces responde 403 y sus sesiones activas se cierran.
- **CA-REP-10.3** Dado un token, cuando supera el límite de tasa configurado, entonces las peticiones excedentes reciben 429.
- **CA-REP-10.4** Dado autenticación básica configurada, cuando se abre el enlace, entonces se exige además usuario y contraseña.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-10.1 | 10.1 | I | Abrir sin token y con un token falso | 403; 0 sesiones creadas |
| T-REP-10.2 | 10.2 | I | Revocar un token con una sesión activa | 403 en la siguiente petición; sesión cerrada |
| T-REP-10.3 | 10.3 | I | Límite de 10 por minuto; enviar 15 | 5 respuestas 429 |
| T-REP-10.4 | 10.4 | I | Autenticación básica activa | 401 sin credenciales; acceso con ellas |

### HU-REP-11 · Docker restringido y contenedores endurecidos (MVP)

Como dev, quiero que el servidor de mi cliente quede protegido aunque mi aplicación tenga vulnerabilidades, para no exponerlo al instalar la réplica (ADR-025, ADR-026).

- **CA-REP-11.1** Dado el proxy del socket, cuando el servidor de réplica hace una llamada fuera de la lista blanca (por ejemplo, un contenedor privilegiado o un montaje de `/`), entonces se rechaza.
- **CA-REP-11.2** Dado un contenedor de sesión, cuando se crea, entonces corre sin privilegios nuevos, con todas las capacidades eliminadas salvo las necesarias, con el perfil seccomp por defecto, con límites de CPU, memoria y procesos, y sin salida a internet.
- **CA-REP-11.3** Dado gVisor configurado y disponible en el servidor, cuando se crea un contenedor de sesión, entonces usa ese runtime; si está configurado pero no disponible, el despliegue falla con un mensaje claro.
- **CA-REP-11.4** Dado el proxy del socket, cuando se despliega, entonces no tiene puertos expuestos fuera de su red interna.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REP-11.1 | 11.1 | I | Pedir al proxy un contenedor privilegiado y un montaje de `/` | Ambos rechazados |
| T-REP-11.2 | 11.2 | I | Inspeccionar un contenedor de sesión | Opciones de seguridad y límites presentes; petición a una IP externa bloqueada |
| T-REP-11.3 | 11.3 | I | Configurar gVisor en un servidor con y sin `runsc` | Con: runtime `runsc` en uso; sin: error claro |
| T-REP-11.4 | 11.4 | I | Escanear puertos del servidor tras desplegar | Proxy del socket inaccesible desde fuera |
