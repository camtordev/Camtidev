# Registro de problemas

Todo lo que no está decidido vive aquí. Ninguna historia marcada con un RP abierto se implementa hasta que ese RP se cierre o se convierta en tarea de prototipo.

| ID | Problema | Estado |
| --- | --- | --- |
| RP-01 | Interfaz de revisión del dev | Decidido: ADR-011 |
| RP-02 | Procesos en segundo plano: detección y arranque | Decidido: diseño en el módulo Ejecución |
| RP-03 | Frontend: URL de la API compilada en la SPA y CORS | Decidido: diseño en el módulo Ejecución |
| RP-04 | Proxy de salida y simuladores: tecnología, certificado propio y catálogo | Decidido: diseño en el módulo Simuladores |
| RP-05 | Datos sintéticos sin seeders | Decidido: diseño en el módulo Datos ficticios |
| RP-06 | Formato del paquete y despliegue | Decidido: diseño en el módulo Empaquetado y despliegue |
| RP-07 | Esquema del modelo del sistema | Decidido: diseño en el módulo Modelo del sistema |
| RP-08 | Licencia | Decidido: ADR-003 |
| RP-09 | Umbrales de fidelidad, cobertura, costo y tiempos | Abierto: fuera de la Fase 0; se define antes de implementar las historias que dependen de umbrales |
| RP-10 | Sesión tras la inactividad | Decidido: ADR-013 |
| RP-11 | Acceso del cliente final | Decidido: ADR-012 |
| RP-12 | Instalar generadores OpenAPI en la copia aislada | Decidido: no se instalan; solo se importan si existen |
| RP-13 | Clonación y reinicio en MySQL | Decidido: volcado lógico por sesión en un servidor compartido (ADR-028) |
| RP-14 | Proveedores de cobro por QR bancario a simular | Decidido: ciclo genérico más perfiles por proveedor |
| RP-15 | Servicios no declarados por dependencias ni contenedores (p. ej. un triplestore): detectarlos por variables con valor por defecto `localhost:<puerto>` (P1-H01) | Abierto: hallazgo de P1; afecta HU-ANA-01, HU-EJE-02, HU-EJE-04 |
| RP-16 | La ruta de salud por defecto `/` da falsos positivos cuando la raíz no depende de los servicios (P1-H02) | Abierto: hallazgo de P1; afecta CA-EJE-06.2 |
| RP-17 | Datos que no viven en una base SQL (RDF, OWL): seed y plantilla fuera del diseño de datos ficticios (P1-H03) | Abierto: hallazgo de P1; afecta HU-DAT-01 a 05, RP-05 |
| RP-18 | Reproducibilidad de la receta en otra máquina: reconstruir imágenes o fijarlas por digest (P1-H04) | Abierto: hallazgo de P1; afecta HU-EJE-05 |
| RP-19 | Versiones no fijadas por el proyecto (gestor de paquetes, Node): Railpack usa la LTS por defecto (P1-H05) | Abierto: hallazgo de P1; afecta HU-EJE-02, HU-EJE-05 |
| RP-20 | Railpack arranca con el script `start` aunque sea un servidor de desarrollo; el flujo asistido debe preguntar también ante fallos de arranque (P1-H06) | Abierto: hallazgo de P1; afecta HU-EJE-02, HU-EJE-04, HU-EJE-08 |
| RP-21 | `./mvnw` antiguos deducen mal `JAVA_HOME` con los shims de mise (P1-H07) | Abierto: hallazgo de P1; afecta HU-EJE-02, HU-EJE-03 |
| RP-22 | Laravel y Spring no validados en P1 (BL-001, BL-002, D-13) | Abierto: riesgo para H10 |
| RP-23 | Railpack requiere el almacén de imágenes de containerd en Docker (`mergeop`); con el almacén clásico la construcción falla. La herramienta debe detectarlo y explicarlo al dev | Abierto: hallazgo en CI; afecta HU-EJE-02 |
