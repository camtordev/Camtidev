# F-INC — proyecto incompleto

Fixture de pruebas de ejecución (HU-EJE-04, HU-EJE-06) y, más adelante, de exploración. Datos de
prueba, no código del producto. Servidor Node sin dependencias (`server.js`), construido con
Railpack.

- `/`: inicio con enlaces a `/clientes` y `/error`.
- `/clientes`: pantalla cuyo script lanza un error de JavaScript.
- `/error`: ruta que responde 500.
- `/oculta`: ruta declarada sin ningún enlace que lleve a ella.

Variables (en `.env.example`):

- `FINC_REQUIRED`: lista de variables que deben tener valor al arrancar; si alguna falta, el
  arranque falla con `Error: missing required environment variable <NOMBRE>`. Las pruebas de
  HU-EJE-04 la usan con una variable sin valor en `.env.example`.
- `FINC_BROKEN_START=1`: variante con el arranque roto (T-EJE-06.3); el proceso termina al iniciar.
