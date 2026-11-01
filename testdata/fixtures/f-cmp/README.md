# F-CMP — proyecto con `docker-compose.yml` funcional

Fixture de las pruebas de HU-EJE-01 (T-EJE-01.1 a T-EJE-01.3). Datos de prueba, no código del
producto.

- `web`: nginx (imagen por digest) que sirve `public/index.html` en el puerto 80 del contenedor,
  publicado como `8080:80`.
- `db`: PostgreSQL (imagen por digest), con el puerto `5432:5432` publicado.

La cascada debe levantarlo tal cual, sin modificar `docker-compose.yml`, e identificar `web` y su
puerto 80. Los puertos fijos del host los reemplaza el archivo de sobrescritura generado.

Variante de T-EJE-01.3: la prueba copia el fixture y cambia la imagen de `web` por una inexistente;
el compose falla y la cascada intenta Railpack, que detecta el sitio estático de `public/`.
