# F-SPLIT

Fixture mínimo de frontend y backend separados que se construye sin Maven ni Composer. Sirve para probar el
gateway de mismo origen (HU-EJE-08, RP-03) en la sesión en la nube.

- `frontend/`: SPA de Vite y React; la URL de la API sale de `VITE_API_URL` y vale `UNSET` en el bundle si el
  build no recibió la variable.
- `backend/`: servidor Node sin dependencias; responde `GET /api/health` y no envía cabeceras CORS.
