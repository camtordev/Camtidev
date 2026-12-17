# F-2FA — verificación en dos pasos

Fixture de T-SIM-04.1 (SMS), T-SIM-04.2 (TOTP) y del código por correo de HU-SIM-03. Datos de prueba, no código del
producto. Servidor Node sin dependencias, construido con Railpack.

Usuarios (`data/users.json`, contraseña `secreto123`):

| Correo | Segundo paso |
| --- | --- |
| `correo@example.com` | Código por correo, enviado por SMTP a `SMTP_HOST:SMTP_PORT` |
| `sms@example.com` | Código por SMS, enviado a `api.twilio.com` |
| `totp@example.com` | Código TOTP (RFC 6238) con el secreto sembrado `JBSWY3DPEHPK3PXP` |

Rutas: `/login` (correo y contraseña), `/verificar` (código) y `/cuenta` (exige el segundo paso).
