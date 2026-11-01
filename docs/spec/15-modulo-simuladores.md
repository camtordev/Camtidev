# Módulo: Simuladores

**Responsabilidad:** reemplazar todo lo externo (autenticación, correo, SMS, pagos, mapas, almacenamiento, APIs de terceros) sin modificar el código del proyecto. **Paso:** 7. **Depende de:** ejecución. *Diseño aprobado en RP-04 (sección siguiente).*

### Diseño de simuladores (RP-04, aprobado)

**Intercepción:** los contenedores del sistema están en una red interna de Docker sin salida. Un DNS propio, escrito en Go, responde a todo host externo con la IP del proxy. El proxy usa la librería goproxy (BSD-3) en modo transparente con MITM, identifica el host por SNI y lo enruta al simulador correspondiente; si no hay simulador, devuelve un error controlado y lo registra.

**Certificado propio:** se genera por proyecto y se guarda en el espacio de trabajo. La receta lo instala en el almacén del sistema operativo del contenedor, en el almacén de Java (`cacerts`), mediante `NODE_EXTRA_CA_CERTS` para Node, `SSL_CERT_FILE` y `REQUESTS_CA_BUNDLE` para Python, en la configuración de OpenSSL y cURL para PHP, y en el navegador de exploración. Una aplicación con *certificate pinning* no se puede simular y queda como "integración no disponible".

**Componentes externos:**

| Servicio | Componente | Licencia |
| --- | --- | --- |
| Correo | Mailpit, con API para leer mensajes | MIT |
| OAuth y OIDC | navikt/mock-oauth2-server, con formulario de login interactivo | MIT |
| Almacenamiento S3 | adobe/S3Mock (implementa parte de la API de S3) | Apache 2.0 |
| Resto del catálogo | Simuladores declarativos servidos por el propio proxy | Propia |

**Simuladores declarativos:** cada servicio es un archivo validado por esquema que declara hosts, patrones de ruta, respuestas con plantillas, escenarios (por ejemplo, pago aprobado y rechazado) y el mapeo de rutas hacia un componente externo cuando corresponde (como las rutas fijas de Google hacia el simulador OIDC). Se agregan sin recompilar.

**Catálogo inicial:**

- Inicio de sesión: Google, Microsoft, GitHub y OIDC genérico (Keycloak, Auth0 y similares configurables por entorno).
- Pagos: Stripe y PayPal.
- SMS: Twilio.
- Mapas: Google Maps.
- Cobro por QR bancario (RP-14): simulador genérico del ciclo generar QR, consultar estado y notificar el pago por webhook a la aplicación; cada banco o agregador (por ejemplo, Red Enlace o BNB) se agrega como perfil declarativo cuando un proyecto lo necesite.

**En la réplica:** el navegador del cliente final está fuera del sandbox, así que el servidor de réplica reescribe las redirecciones hacia proveedores de autenticación externos para que apunten al simulador que él mismo sirve (HU-REP-09).

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-SIM-01 | `simulators` | goproxy en modo transparente y DNS con `miekg/dns`, en un contenedor propio; certificado generado con `crypto/x509` e instalado por la receta |
| HU-SIM-02 | `simulators` | navikt/mock-oauth2-server por digest; perfiles del catálogo para Google, Microsoft, GitHub y OIDC genérico |
| HU-SIM-03 | `simulators` | Mailpit por digest; lectura de mensajes con su API REST |
| HU-SIM-04 | `simulators` | Simulador declarativo de Twilio; códigos TOTP generados con la biblioteca estándar (RFC 6238) |
| HU-SIM-05 | `simulators`, `simulators/` | Simuladores declarativos (Stripe, PayPal, Google Maps, QR genérico) servidos por el proxy; adobe/S3Mock por digest |

### HU-SIM-01 · Proxy de salida (MVP)

Como dev, quiero que todo el tráfico externo pase por un proxy controlado, para simular servicios sin tocar el código y sin que nada salga a internet.

- **CA-SIM-01.1** Dado cualquier petición saliente del sandbox, cuando ocurre, entonces pasa por el proxy.
- **CA-SIM-01.2** Dado una petición HTTPS, cuando el proxy la intercepta, entonces la conexión es válida porque el certificado propio del sandbox está instalado en los contenedores y en el navegador.
- **CA-SIM-01.3** Dado cada petición, cuando se resuelve, entonces se registran host, método, ruta y qué simulador respondió, o "sin simulador".
- **CA-SIM-01.4** Dado el certificado propio, cuando termina la ejecución, entonces no queda instalado en la máquina del dev.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-SIM-01.1 | 01.1 | I | F-EXT | Todas las llamadas externas aparecen en el registro del proxy |
| T-SIM-01.2 | 01.2 | I | Petición HTTPS desde la app y desde el navegador | Sin errores de certificado |
| T-SIM-01.3 | 01.3 | I | F-EXT | Cada entrada con host, método, ruta y simulador |
| T-SIM-01.4 | 01.4 | I | Ejecución completa | El almacén de certificados del host no contiene el certificado |

### HU-SIM-02 · Inicio de sesión con proveedores externos (MVP)

Como dev, quiero que el login con Google u otros proveedores OAuth funcione en la réplica, para mostrar el flujo completo sin conexión real.

- **CA-SIM-02.1** Dado un proveedor configurable por variables de entorno, cuando se levanta el sistema, entonces apunta al proveedor simulado.
- **CA-SIM-02.2** Dado URLs del proveedor fijas en el código, cuando la app las llama, entonces el proxy responde con el proveedor simulado.
- **CA-SIM-02.3** Dado el flujo de login, cuando se completa, entonces la app recibe un usuario de prueba con datos conocidos.
- **CA-SIM-02.4** Dado la pantalla del proveedor simulado, cuando se muestra, entonces indica visiblemente que es una simulación.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-SIM-02.1 | 02.1 | A | F-OAU, variante configurable | Login completo; ninguna petición a Google |
| T-SIM-02.2 | 02.2 | A | F-OAU, variante con URLs fijas | Login completo; el proxy registra la intercepción |
| T-SIM-02.3 | 02.3 | A | Cualquiera de las dos | Sesión iniciada con el correo del usuario de prueba |
| T-SIM-02.4 | 02.4 | A | Captura de la pantalla del proveedor | Texto de simulación visible |

### HU-SIM-03 · Capturador de correo (MVP)

Como dev, quiero que ningún correo salga y que todos queden capturados, para que los flujos que envían correos funcionen.

- **CA-SIM-03.1** Dado un correo enviado por la app, cuando se envía, entonces queda capturado y no sale del sandbox.
- **CA-SIM-03.2** Dado un correo capturado, cuando la exploración lo necesita, entonces puede leer su asunto, cuerpo, enlaces y códigos.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-SIM-03.1 | 03.1 | I | F-LAR: recuperación de contraseña | Correo en el capturador; 0 conexiones SMTP externas |
| T-SIM-03.2 | 03.2 | I | Mismo correo | El enlace de recuperación se obtiene por la API del capturador |

### HU-SIM-04 · Códigos por SMS y TOTP (MVP)

Como dev, quiero que los códigos de verificación funcionen, para que los flujos con 2FA se puedan recorrer.

- **CA-SIM-04.1** Dado un SMS enviado por un proveedor externo, cuando la app lo envía, entonces el proxy lo captura y su código es legible.
- **CA-SIM-04.2** Dado un 2FA por TOTP, cuando se requiere, entonces el código se genera con el secreto sembrado en el usuario de prueba.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-SIM-04.1 | 04.1 | A | F-2FA, variante SMS | Login completado con el código capturado |
| T-SIM-04.2 | 04.2 | A | F-2FA, variante TOTP | Login completado con el código generado |

### HU-SIM-05 · Servicios de terceros (MVP)

Como dev, quiero que pagos, mapas, almacenamiento y otras APIs se simulen, para que la réplica no dependa de ellos.

- **CA-SIM-05.1** Dado un servicio con simulador en el catálogo, cuando la app lo llama, entonces responde el simulador con datos coherentes.
- **CA-SIM-05.2** Dado un pago simulado, cuando se procesa, entonces se puede obtener tanto éxito como rechazo.
- **CA-SIM-05.3** Dado un servicio sin simulador, cuando la app lo llama, entonces recibe un error controlado, se registra y la funcionalidad se marca como "integración no disponible".
- **CA-SIM-05.4** Dado almacenamiento de archivos compatible con S3, cuando la app sube o descarga, entonces funciona contra un almacenamiento local del sandbox.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-SIM-05.1 | 05.1 | I | F-EXT: llamada al servicio de mapas | Respuesta del simulador con forma válida |
| T-SIM-05.2 | 05.2 | A | F-EXT: pago con dos tarjetas de prueba | Un pago aprobado y uno rechazado |
| T-SIM-05.3 | 05.3 | I | Llamada a un host sin simulador | Error controlado; registro; funcionalidad marcada |
| T-SIM-05.4 | 05.4 | I | Proyecto de prueba que sube un archivo a S3 | Archivo recuperable desde el almacenamiento local |
