# Módulo simulators

## HU-SIM-01 — Proxy saliente, DNS y autoridad propia

Estado: hecha en lo que no necesita Docker (T-SIM-01.1 a .4 con U sobre loopback). Falta el cableado a la etapa
`simulators` y a `execution` (dns, red interna, montaje de la CA), que llega con HU-CLI-01 y HU-EJE-09.

### Paquetes y archivos
- `internal/simulators` (`simulators.go`): `Manager` (`New`, `Start`, `Log`, `ProxyAddrs`, `Stop`), `Options`, `Network`.
- `internal/simulators/ca`: `Authority` (`Generate`, `Load`, `Leaf`, `CertPEM`, `Pool`, `TLSCertificate`), permisos 0600
  y directorio 0700; `trust.go` con `TrustFor(language)` (variables, archivos y comando previo por lenguaje).
- `internal/simulators/catalog`: `Load(fs.FS)`, `ForHost`, `Match`, `Respond`; rechaza campos desconocidos y hosts repetidos.
- `internal/simulators/dns`: servidor `miekg/dns`; nombres internos al upstream (Docker 127.0.0.11), externos al proxy.
- `internal/simulators/proxy`: HTTP y HTTPS; certificado por SNI firmado por la CA; 502 JSON sin simulador; `Log`.
- `simulators/*.yaml` (catálogo embebido: `payments`, `maps`) y `schemas/simulator.schema.json`.

### Pruebas
| ID | Tipo | Resultado |
|---|---|---|
| T-SIM-01.1 | U | pasa: un host externo resuelve a la IP del proxy; un nombre interno sin upstream da NXDOMAIN |
| T-SIM-01.2 | U | pasa: un cliente que confía en la CA recibe la respuesta del simulador por HTTPS; sin la CA falla |
| T-SIM-01.3 | U | pasa: host sin simulador → 502 JSON `bunji-simulators` y entrada `sin simulador` en `log.jsonl` |
| T-SIM-01.4 | U | pasa: `ca.pem` y `ca.key` en `<workspace>/ca` con 0600; nada se instala en el host |

Las I con contenedores reales (F-EXT) quedan escritas para la máquina del dev cuando exista la etapa.

### Decisiones dentro del margen
- **No se usa goproxy.** El modo transparente (DNS que redirige + SNI/Host) se resuelve con `crypto/tls` y
  `net/http`; goproxy solo aporta MITM por CONNECT, que aquí no se usa. Se evita una dependencia. `go mod tidy`
  la retiró de `go.mod`; `miekg/dns` pasa a directa. También salió `gofakeit` (aún sin uso; HU-DAT-03 la vuelve a pedir).
- Catálogo mínimo declarativo (id, versión, hosts, rutas estáticas); el motor de respuestas llega con HU-SIM-05.
- La hora del registro va en un campo aparte (`time`) y sale del reloj inyectado.

### Pendiente
Etapa `simulators` antes de `execution`; `dns:` y red interna en la receta; montar la CA según `TrustFor`; instalarla
en el navegador de exploración; fixture F-EXT.

## HU-SIM-03 — Capturador de correo

Estado: hecha. El servicio Mailpit por digest y el apuntado de `MAIL_*`/`SPRING_MAIL_*` ya existían (HU-EJE-06).
Esta historia añade el lector.

- `internal/simulators/mail`: `Client` (`New`, `List`, `Get`, `Latest(subject)`, `Clear`) sobre la API REST de Mailpit;
  `Message{ID, Subject, To, Body, Links, Codes}`. Enlaces sin repetir y en orden; códigos de 4 a 8 dígitos buscados
  en el texto sin las URLs (para no tomar números de un token); `ErrNoMessage`.
- Pruebas: T-SIM-03.2 (U, API simulada con httptest) pasa. La I `TestSIM03_MessageIsCapturedAndReadByAPI`
  (Mailpit real por SMTP, build tag integration) está escrita y falta correrla: el demonio Docker no corre en la nube.
  T-SIM-03.1 con F-LAR (recuperación de contraseña, 0 SMTP externos) se completa con EJE-09 (red interna) en la máquina del dev.
- `explore` aún no usa el cliente (HU-EXP-xx de H6 lo cablea).

## HU-SIM-02, HU-SIM-04 y HU-SIM-05 — Catálogo declarativo, login simulado, SMS/TOTP y terceros

Se hicieron juntas porque comparten el motor del catálogo (un solo commit).

### Motor del catálogo (`internal/simulators/catalog`, `proxy`)
- Ruta: `method`, `path` (`*` = un segmento, `/**` = resto), `when{param, equals|prefix|contains}` para escenarios
  (la primera ruta que coincide gana), `status`, `headers`, `body` (text/template con `param`, `seq`, `json`),
  `capture`, `forward{to, path, path_style_bucket, banner}` y `webhook{url, content_type, body}`.
- Hosts con comodín `*.dominio`. `Request` lee query, formulario y JSON. Validación estricta al cargar (campos
  desconocidos, escenarios mal formados, plantillas que no compilan, hosts repetidos). Esquema en `schemas/simulator.schema.json`.
- `proxy`: `Captures` (peticiones guardadas por simulador, contador `seq` para ids estables), reenvío con
  `httputil.ReverseProxy.Rewrite`, banner HTML (`addBanner`) y webhook solo hacia direcciones del sandbox
  (loopback, privadas, nombres sin punto o `.internal`): una petición no puede hacer que el simulador llegue a internet.
- `Manager`: `Options.Components` (nombre → URL base), `Captures()`, `Unavailable()` (hosts llamados sin simulador).

### HU-SIM-02 — Login con proveedores
`simulators/{google,microsoft,github}.yaml` mapean los hosts y rutas reales (autorizar, token, userinfo, jwks,
discovery) al componente `oidc` y muestran el banner "SIMULACIÓN" en cada página HTML. `sandbox.OIDCSimulator()`
(navikt/mock-oauth2-server 2.3.0 por digest, login sin formulario, usuario de prueba `usuario.prueba@example.test`)
y `simulatedVars` apuntan `OIDC_ISSUER*`, `*_CLIENT_ID/SECRET` del `.env.example` al simulador (solo variables que el proyecto declara).
Límite: el emisor de los tokens es `http://<host de la petición>/default`; una app que valide el `iss` contra
`https://accounts.google.com` lo rechazará. OIDC genérico no necesita archivo de catálogo (se configura por variables).
- Pruebas U que pasan: `TestSIM02_FixedGoogleURLsGoToTheOIDCSimulatorWithBanner` (T-SIM-02.2 y .4: URLs fijas llegan al
  componente, el proxy registra `google`, la pantalla lleva el banner), `TestSIM_SimulatedComponentsAreWiredThroughTheEnvironment`
  (T-SIM-02.1: variables configurables apuntan al simulador, sin credenciales reales).
- Pendientes A (T-SIM-02.1 a .3 de punta a punta): requieren fixture F-OAU y Docker.

### HU-SIM-04 — SMS y TOTP
`simulators/twilio.yaml` (captura `POST .../Messages[.json]`, responde con la forma real), `internal/simulators/sms`
(`Last(captures, to)` con el código de 4–8 dígitos) y `internal/simulators/otp` (`Code(secret, t)`, RFC 6238 con los
vectores del RFC). `config.User.TOTPSecret` (+ esquema en sus dos copias) lleva el secreto sembrado.
- U que pasan: `TestSIM04_1_SMSIsCapturedAndItsCodeRead`, `TestSIM04_2_TOTPFollowsRFC6238`. Pendientes: A con F-2FA.

### HU-SIM-05 — Terceros
Catálogo: `payments.yaml` (Stripe: tarjeta 4242… y cualquier token aprobados; `4000000000000002` y `tok_chargeDeclined`
rechazados con 402), `paypal.yaml`, `maps.yaml`, `qr-bank.yaml` (generar QR, estado, webhook de pago), `s3.yaml`
(reenvío a S3Mock, de dirección virtual a estilo ruta). `sandbox.S3Storage()` (adobe/s3mock 5.2.3 por digest, bucket `app`) y
variables `AWS_*`. Host sin simulador: 502 controlado + registro + `Manager.Unavailable()`.
- U que pasan: T-SIM-05.1 (mapas), T-SIM-05.2 (dos tarjetas: aprobada y rechazada), T-SIM-05.3 (hosts sin simulador),
  T-SIM-05.4 en su parte del proxy (PUT/GET virtual → estilo ruta), webhook QR y rechazo del webhook externo.
- Pendiente: marcar la funcionalidad en el modelo (entidad `int_` con `disponible: false`) — el modelo es de H7; por ahora
  `Unavailable()` entrega la lista y la etapa la escribirá en `simulators/unavailable.json`. Fixtures F-EXT, F-OAU, F-2FA y
  las I/A con Docker (no corre en la nube) quedan para la máquina del dev.
