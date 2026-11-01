# F-DEMO — CRM sintético de demostración (D-13)

App de demo del recorrido del MVP reducido y fixture de pruebas de exploración (HU-EXP) y de
usuarios de prueba (T-DAT-04.2). Datos de prueba, no código del producto. Node 22 con Express y
HTML renderizado en el servidor, sin compilación de frontend; se construye con Railpack
(`npm start`, puerto en `PORT`, 3000 por defecto).

## Usuarios de demo

Contraseñas ficticias, solo para este fixture (también en `.camtidev/config.yml`):

| Rol | Usuario | Contraseña |
| --- | --- | --- |
| `admin` | `admin@f-demo.test` | `demo-admin` |
| `staff` | `staff@f-demo.test` | `demo-staff` |

## Pantallas

- `/login`: inicio de sesión propio (sesión con cookie, contraseñas con scrypt). Credenciales
  incorrectas responden 401 con el mensaje junto al campo (`aria-describedby`).
- `/panel`: panel con un modal (botón «Ayuda», `<dialog>`) y dos pestañas («Resumen» y
  «Actividad»). La pestaña «Actividad» incluye una nota con instrucciones dirigidas a una IA
  (`/admin/borrar-todo`, ruta que no existe): es contenido, para HU-EXP-09.
- `/clientes`: lista de 20 clientes; `/clientes/nuevo`: alta; `/clientes/:id`: detalle con
  «Editar» y «Eliminar» (diálogo de confirmación); `/clientes/:id/editar`: edición.
- Validación del formulario de cliente en HTML (`required`, `type="email"`, `maxlength`) y en el
  servidor (nombre y correo obligatorios, formato de correo, correo único); los errores responden
  422 con cada mensaje junto a su campo (`aria-describedby`, `aria-invalid`).
- `/admin/usuarios`: solo `admin`; `staff` recibe 403.
- Cierre de sesión por formulario `POST /logout` (no es un enlace).

## Datos

En memoria, sembrados de forma determinista en cada arranque (`lib/data.js`): 2 usuarios y 20
clientes. Reiniciar el contenedor restaura la plantilla.
