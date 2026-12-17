# F-EXT — llamadas a servicios externos

Fixture de T-SIM-01.1, 01.3, T-SIM-05.1 a 05.3 y T-REP-07.2. Datos de prueba, no código del producto. Servidor Node
sin dependencias, construido con Railpack.

- `/pagar`: cobra con `POST https://api.stripe.com/v1/charges`. La tarjeta `4242424242424242` se aprueba y
  `4000000000000002` se rechaza.
- `/mapa?direccion=...`: geocodifica con `https://maps.googleapis.com/maps/api/geocode/json`.
- `/clima`: llama a `api.weather-example.com`, que no tiene simulador; la página muestra «no está disponible».
