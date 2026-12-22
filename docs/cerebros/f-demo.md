# Cerebro de F-DEMO CRM

Formato `bunji-brain/1` · análisis `2e3f23075129` · stack: javascript/express

Roles: staff, admin

## Pantallas (10)

### `/`
_método GET_
_Pantalla conocida por el código; no se llegó a ella con el navegador._

### `/admin/usuarios` — Usuarios · F-DEMO CRM
_método GET · protegida por auth,adminOnly_

Acciones:
- navigate «Usuarios» → `/admin/usuarios` [success] (roles: admin)
- navigate «Clientes» → `/clientes` [success] (roles: admin)
- navigate «Panel» → `/panel` [success] (roles: admin)

### `/clientes` — Clientes · F-DEMO CRM / Nuevo cliente · F-DEMO CRM
_método GET · protegida por auth_

Campos:
- `city` (select)
- `email` (email) **obligatorio** — reglas: email, required
- `name` (text) **obligatorio** — reglas: maxLength(80), required
- `phone` (tel)

Acciones:
- navigate «Usuarios» → `/admin/usuarios` [success] (roles: admin)
- navigate «Clientes» → `/clientes` [success] (roles: staff, admin)
- navigate «Nuevo cliente» → `/clientes/nuevo` [success] (roles: admin, staff)
- navigate «Nicolás Rodríguez», «Sebastián Gómez», «Camila Martínez», «Mateo López» y 6 más → `/clientes/{id}` [success] (roles: staff, admin)
- navigate «Panel» → `/panel` [success] (roles: admin, staff)

### `/clientes/:id`
_método GET · protegida por auth,loadCustomer_
_Pantalla conocida por el código; no se llegó a ella con el navegador._

### `/clientes/:id/editar`
_método GET · protegida por auth,loadCustomer_
_Pantalla conocida por el código; no se llegó a ella con el navegador._

### `/clientes/nuevo` — Nuevo cliente · F-DEMO CRM
_método GET · protegida por auth_

Campos:
- `city` (select)
- `email` (email) **obligatorio** — reglas: unique, required, email
- `name` (text) **obligatorio** — reglas: maxLength(80), required
- `phone` (tel)

Acciones:
- navigate «Usuarios» → `/admin/usuarios` [success] (roles: admin)
- navigate «Clientes», «Cancelar» → `/clientes` [success] (roles: staff, admin)
- submit «Guardar» → `/clientes` [validation_error] (roles: admin, staff)
- submit «Guardar» → `/clientes/{id}` [success] (roles: admin, staff)
- navigate «Panel» → `/panel` [success] (roles: admin, staff)

### `/clientes/{id}` — Editar cliente · F-DEMO CRM / Lucía García · F-DEMO CRM
_método GET_

Campos:
- `city` (select)
- `email` (email) **obligatorio** — reglas: email, required
- `name` (text) **obligatorio** — reglas: maxLength(80), required
- `phone` (tel)

Acciones:
- navigate «Usuarios» → `/admin/usuarios` [success] (roles: admin)
- navigate «Clientes», «Volver a clientes» → `/clientes` [success] (roles: staff, admin)
- navigate «Editar» → `/clientes/{id}/editar` [success] (roles: staff, admin)
- navigate «Panel» → `/panel` [success] (roles: admin, staff)

### `/clientes/{id}/editar` — Editar cliente · F-DEMO CRM
_método GET_

Campos:
- `city` (select)
- `email` (email) **obligatorio** — reglas: unique, required, email
- `name` (text) **obligatorio** — reglas: maxLength(80), required
- `phone` (tel)

Acciones:
- navigate «Usuarios» → `/admin/usuarios` [success] (roles: admin)
- navigate «Clientes», «Cancelar» → `/clientes` [success] (roles: admin, staff)
- submit «Guardar cambios» → `/clientes/{id}` [validation_error] (roles: admin, staff)
- submit «Guardar cambios» → `/clientes/{id}` [success] (roles: admin, staff)
- navigate «Panel» → `/panel` [success] (roles: admin, staff)

### `/login` — Iniciar sesión · F-DEMO CRM
_método GET_

Campos:
- `email` (email) **obligatorio** — reglas: email, required
- `password` (password) **obligatorio** — reglas: required

Acciones:
- submit «Entrar» → `/panel` [success] (roles: admin, staff)

### `/panel` — Panel · F-DEMO CRM
_método GET · protegida por auth_

Acciones:
- navigate «Usuarios» → `/admin/usuarios` [success] (roles: admin)
- navigate «Clientes» → `/clientes` [success] (roles: admin, staff)
- navigate «Nuevo cliente» → `/clientes/nuevo` [success] (roles: admin, staff)
- click «Ayuda» → `/panel` [success] (roles: admin, staff)
- navigate «Panel» → `/panel` [success] (roles: admin, staff)
- submit «Actividad», «Resumen» → `/panel` [success] (roles: staff, admin)
