# Modelo de F-LAR hecho a mano (D-04)

`model.json` es el modelo del sistema de un CRM mínimo tipo Laravel, escrito a mano para
T-MOD-01.2, T-MOD-02.2 y T-MOD-04.1 mientras no existe la exploración real (H6). Al cerrar H6 se
compara con el modelo producido por la exploración y las diferencias van a la bitácora.

Los IDs y hashes se calcularon con la regla del módulo (prefijo + 12 hex del SHA-256 de la clave
natural; `sha256:` del archivo para las evidencias). `model.Decode` verifica el esquema, que cada ID
coincide con su clave natural y que toda referencia existe.

## Contenido

- Roles: `admin` (`rol_8c6976e5b541`) y `staff` (`rol_1562206543da`); `credentials_ref` apunta al
  rol de `config.yml`, nunca a credenciales.
- Pantallas (todas visibles): `/login` (pública), `/dashboard`, `/customers`, `/customers/create`,
  `/customers/{customer}` (admin y staff) y `/users` (solo admin; hechos de análisis estático e
  introspección).
- Campos de `/customers/create`: `name` (`required`, `maxLength 100`) y `email` (`required`, `email`,
  `unique:customers,email`), con mensajes en español observados en el sandbox.
- Discrepancia: `name` `maxLength` 255 (FormRequest, estático) contra 100 (atributo `maxlength`
  observado); prevalece 100 y el hecho de 255 queda en conflicto como evidencia.
- `model-resources/`: copia mínima del código (`source/`), evidencias (`evidence/screenshots`,
  `evidence/network`, `evidence/introspection`) y `evidence-index.json` con el hash de cada captura.

## Estados

| Nombre | ID | Pantalla |
| --- | --- | --- |
| login | `stt_4592e27afa74` | `/login` |
| inicio | `stt_a16469695fc0` | `/dashboard` |
| lista de clientes | `stt_43f6d54ce460` | `/customers` |
| formulario de cliente | `stt_9a9a0d367faf` | `/customers/create` |
| formulario con errores | `stt_1943f81e6c0e` | `/customers/create` |
| detalle de cliente | `stt_81abf7e33d58` | `/customers/{customer}` |
| menú de acciones del cliente | `stt_3b0939308249` | `/customers/{customer}` (desplegable) |
| cliente creado | `stt_bf6e6f1ca65c` | `/customers/{customer}` |
| usuarios | `stt_8522ea3b133f` | `/users` |

## Transiciones (cada una existe para admin y para staff, salvo la última)

1. login → (enviar "Iniciar sesión") → inicio
2. inicio → (navegar "Clientes") → lista de clientes
3. inicio → (navegar "Último cliente") → detalle de cliente
4. lista de clientes → (navegar "Nuevo cliente") → formulario de cliente
5. detalle de cliente → (clic "Acciones") → menú de acciones del cliente
6. menú de acciones del cliente → (navegar "Nuevo cliente") → formulario de cliente
7. formulario de cliente → (enviar "Guardar") → cliente creado (éxito)
8. formulario de cliente → (enviar "Guardar") → formulario con errores (error de validación)
9. inicio → (navegar "Usuarios") → usuarios (solo admin)

## Ruta más corta verificada a mano: inicio → cliente creado (staff)

Desde inicio hay dos caminos hacia el formulario: por la lista de clientes (2 pasos) y por el
detalle y su menú de acciones (3 pasos). La transición 8 no cuenta porque no tiene éxito.

| Paso | Transición | Acción | Elemento | Destino |
| --- | --- | --- | --- | --- |
| 1 | `trn_e59703d017c5` | `act_1ba0fb50e438` (navigate) | "Clientes" | lista de clientes |
| 2 | `trn_b87b03ae9708` | `act_de8b280f6f6a` (navigate) | "Nuevo cliente" | formulario de cliente |
| 3 | `trn_3a0209e1a376` | `act_f97c354e69b5` (submit) | "Guardar" | cliente creado |

Para admin la ruta es la misma con `trn_10349e04ac9a`, `trn_d690219251fe` y `trn_f573ad9bb039`.

- Con `/customers` oculta: ruta alternativa de 4 pasos inicio → detalle de cliente → menú de
  acciones → formulario de cliente → cliente creado (`trn_cb788ae06a49`, `trn_ed30ba6bddc9`,
  `trn_0effd05bc688`, `trn_3a0209e1a376`).
- Con `/customers/create` oculta: sin ruta.
- staff de inicio a usuarios: sin ruta; admin: un paso (`trn_8f66097afee2`).
