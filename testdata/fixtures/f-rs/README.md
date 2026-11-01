# F-RS — React + Spring sin docker-compose

Fixture de T-EJE-02.3 (componentes que se comunican) y, más adelante, de HU-EJE-08 y HU-DAT-04.
Datos de prueba, no código del producto. Escrito a mano, mínimo.

- `frontend/`: SPA con Vite y React. La URL de la API se compila desde `VITE_API_URL`
  (`frontend/.env.example`), usada en `src/api.js`. Pantallas: login y clientes (lista y alta).
- `backend/`: Spring Boot 3.5 (Java 21) sin Spring Security: JWT HS256 propio (`Jwt.java`,
  `AuthFilter.java`), roles `ADMIN` y `STAFF` (`/api/users` solo `ADMIN`), Bean Validation en
  `Customer` (`@NotBlank`, `@Email`, `@Size`), PostgreSQL por `SPRING_DATASOURCE_*` y
  `GET /api/health` sin autenticación.
- `DataSeeder` crea `admin@f-rs.test` y `staff@f-rs.test` (contraseña `password`) y dos clientes.
- Sin `docker-compose.yml`: la cascada construye ambos con Railpack y levanta PostgreSQL.

La construcción del backend descarga dependencias de Maven Central con Java: en la sesión en la nube
no se puede (BL-002); la prueba que lo usa corre en CI.
