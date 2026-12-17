# F-OAU — inicio de sesión con Google por OAuth

Fixture de las pruebas A de HU-SIM-02 (T-SIM-02.1 a 02.4) y de T-REP-09.1. Datos de prueba, no código del producto.
Servidores Node sin dependencias, construidos con Railpack.

- `configurable/`: la dirección del proveedor viene del entorno (`OIDC_ISSUER`, `OIDC_CLIENT_ID`,
  `OIDC_CLIENT_SECRET`). El sandbox apunta `OIDC_ISSUER` al simulador, así que no hay ninguna petición a Google.
- `fixed/`: las URL de Google están escritas en el código (`accounts.google.com`, `oauth2.googleapis.com`,
  `www.googleapis.com`) y solo el proxy de los simuladores las desvía.

Rutas en ambas: `/` (inicio), `/login` (redirige al proveedor), `/callback` (recibe el código y abre la sesión),
`/perfil` (muestra el correo del usuario, exige sesión) y `/salir`.

Resultado esperado: tras el login con el usuario de prueba del simulador, `/perfil` muestra su correo.
