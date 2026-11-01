# Módulo: Empaquetado y despliegue

**Responsabilidad:** producir un paquete versionado con todo lo necesario y desplegarlo con un comando. **Pasos:** 12, 13. **Depende de:** modelo del sistema, revisión, ejecución (receta), datos ficticios (plantilla). *Diseño aprobado en RP-06.*

### Diseño del paquete y despliegue (RP-06, aprobado)

**Contenido del paquete:** un `compose.yml` que levanta el servidor de réplica, el servidor de base de datos y los simuladores; un manifiesto con la versión y los hashes; el modelo publicado; la plantilla de datos; y la configuración del despliegue. Las imágenes se referencian por digest, nunca por etiqueta.

**Distribución:** por defecto, las imágenes se publican en el registro que elija el dev (GHCR, Docker Hub o uno privado). Como opción, el paquete se exporta como un único archivo `.tar` con todas las imágenes, para servidores sin acceso a un registro.

**Orquestación:** Docker Compose levanta los servicios fijos. El servidor de réplica crea un **contenedor de la aplicación por sesión**, con su propia base clonada, usando la API de Docker. Es necesario porque una aplicación se conecta a una sola base y no puede atender sesiones con bases distintas sin modificarla.

**Riesgo registrado:** el acceso a la API de Docker equivale a privilegios de administrador en el servidor. Se trata en el modelo de amenazas.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-EMP-01 | `pack`, `manifest` | `compose.yml` generado con imágenes por digest; manifiesto con SHA-256 por componente, con tipos, lectura y verificación en `internal/manifest` (D-01): `pack` lo escribe y `camtidev-replica` lo verifica al arrancar |
| HU-EMP-02 | `pack` | El comando de despliegue es `docker compose up -d` sobre el paquete; verificación de salud con `healthcheck` de Compose; imágenes publicadas con `ImagePush` y exportación `.tar` con `ImageSave` del cliente de Docker |
| HU-EMP-03 | `pack`, `replica` | La key llega solo como variable de entorno del contenedor `camtidev-replica`; nunca se escribe en el paquete |
| HU-EMP-04 | `pack`, `config` | Archivo de configuración del despliegue validado con esquema antes de levantar servicios |
| HU-EMP-05 | `pack` | Cada versión en su propia carpeta; actualizar y revertir cambian el `compose.yml` activo y conservan la configuración |

### HU-EMP-01 · Paquete versionado e íntegro (MVP)

Como dev, quiero un paquete versionado con todo lo necesario, para entregar exactamente lo que revisé.

- **CA-EMP-01.1** Dado una generación revisada, cuando se empaqueta, entonces el paquete contiene las imágenes del sistema, el servidor de réplica, el agente, el modelo publicado, la plantilla de datos y la configuración.
- **CA-EMP-01.2** Dado el paquete, cuando se genera, entonces su versión combina el SHA del proyecto y la versión de la herramienta, y un manifiesto lista el hash de cada componente.
- **CA-EMP-01.3** Dado un paquete alterado, cuando se despliega, entonces la verificación de integridad falla y no arranca.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EMP-01.1 | 01.1 | I | Empaquetar F-LAR | Los seis componentes presentes |
| T-EMP-01.2 | 01.2 | U | Inspeccionar el manifiesto | Versión correcta; hash por componente |
| T-EMP-01.3 | 01.3 | I | Modificar un byte del modelo dentro del paquete | Despliegue rechazado por integridad |

### HU-EMP-02 · Despliegue con un comando (MVP)

Como dev, quiero desplegar la réplica con un solo comando en cualquier servidor con Docker, para entregarla sin esfuerzo.

- **CA-EMP-02.1** Dado un servidor con Docker, cuando ejecuto el comando de despliegue, entonces se levantan el servidor de réplica y el agente.
- **CA-EMP-02.2** Dado el despliegue, cuando termina, entonces se verifica su salud y se muestra la URL de acceso.
- **CA-EMP-02.3** Dado un fallo, cuando ocurre, entonces el mensaje indica el componente y se conservan sus logs.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EMP-02.1 | 02.1 | A | Máquina limpia con Docker y el paquete de F-LAR | Réplica accesible tras un solo comando |
| T-EMP-02.2 | 02.2 | A | Mismo despliegue | Salud correcta; URL impresa |
| T-EMP-02.3 | 02.3 | I | Puerto ocupado | Error que nombra el componente y el puerto; logs disponibles |

### HU-EMP-03 · Secretos solo en el servidor (MVP)

Como dev, quiero que mi API key nunca salga del servidor, para que nadie la obtenga desde el navegador (RF12).

- **CA-EMP-03.1** Dado el paquete, cuando se inspecciona, entonces no contiene la API key.
- **CA-EMP-03.2** Dado la réplica en uso, cuando se inspecciona todo el tráfico del navegador, entonces la key no aparece.
- **CA-EMP-03.3** Dado que falta la key en el servidor, cuando se despliega, entonces la réplica funciona y el agente informa que no está disponible.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EMP-03.1 | 03.1 | U | Buscar `sk-test-SECRETO` en el paquete | 0 coincidencias |
| T-EMP-03.2 | 03.2 | A | Sesión con 5 preguntas al agente; capturar tráfico | 0 coincidencias |
| T-EMP-03.3 | 03.3 | A | Desplegar sin key | Réplica navegable; agente con mensaje de no disponible |

### HU-EMP-04 · Configuración del despliegue (MVP)

Como dev, quiero configurar puerto, URL base, límites e idioma del despliegue, para adaptarlo a mi servidor y a mi cliente.

- **CA-EMP-04.1** Dado puerto y URL base, cuando se despliega, entonces la réplica funciona detrás de un proxy inverso con esa URL.
- **CA-EMP-04.2** Dado sesiones simultáneas máximas, tiempo de inactividad, límites del agente e idioma por defecto, cuando se despliega, entonces se aplican.
- **CA-EMP-04.3** Dado una configuración inválida, cuando se despliega, entonces falla antes de levantar nada, con el campo culpable.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EMP-04.1 | 04.1 | I | Proxy inverso con ruta `/demo` | Navegación completa bajo `/demo` |
| T-EMP-04.2 | 04.2 | I | Máximo 1 sesión; abrir 2 | La segunda recibe el comportamiento de HU-REP-05 |
| T-EMP-04.3 | 04.3 | U | Puerto `abc` | Error con el campo; nada levantado |

### HU-EMP-05 · Actualización y reversión (MVP)

Como dev, quiero actualizar un despliegue a una versión nueva y poder volver atrás, para entregar cambios sin riesgo.

- **CA-EMP-05.1** Dado un despliegue activo, cuando despliego una versión nueva, entonces se conserva la configuración del despliegue.
- **CA-EMP-05.2** Dado una versión anterior disponible, cuando pido revertir, entonces vuelve a esa versión.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-EMP-05.1 | 05.1 | A | Desplegar v1 con puerto propio; luego v2 | v2 activa en el mismo puerto |
| T-EMP-05.2 | 05.2 | A | Revertir a v1 | v1 activa |

### HU-EMP-06 · Servicio hospedado (posterior al MVP)

Como dev, quiero publicar en el servicio hospedado, para no operar servidores. Sus criterios y pruebas se definen cuando entre en alcance.
