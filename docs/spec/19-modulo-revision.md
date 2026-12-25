# Módulo: Revisión

**Responsabilidad:** permitir que el dev ajuste lo que verá su cliente antes de publicar, y conservar esas decisiones. **Paso:** 11. **Depende de:** modelo del sistema. *Interfaz del MVP: archivo de decisiones y comando review (ADR-011).*

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-REV-01 a HU-REV-05 | `review`, `cli` | `review.yml` con `go.yaml.in/yaml/v3`, validado con su esquema; el comando `review` lista los pendientes y escribe el archivo solo cuando el dev lo pide; aplicación determinista sobre el modelo, que excluye lo oculto del modelo publicado |

### HU-REV-01 · Visibilidad de pantallas (MVP)

Como dev, quiero decidir cómo aparece cada pantalla, para controlar lo que ve mi cliente (RF16).

Estados de visibilidad: visible, con advertencia, en desarrollo, oculta.

- **CA-REV-01.1** Dado una pantalla, cuando cambio su visibilidad, entonces el cambio se refleja en el modelo publicado.
- **CA-REV-01.2** Dado una pantalla "con errores" detectada, cuando no hay decisión del dev, entonces queda oculta por defecto.
  > **D-22 (2026-12-25), lectura de CA-REV-01.2:** si los únicos problemas de la pantalla son errores de JavaScript o
  > peticiones fallidas, y alguien la vio con controles, sin decisión del dev queda «con advertencia» en lugar de oculta. Sigue
  > «con errores», con su evidencia, y en los pendientes de revisión. Con una respuesta 5xx, en blanco o fuera de tiempo sigue
  > oculta.
- **CA-REV-01.3** Dado una pantalla oculta, cuando se publica, entonces no es navegable en la réplica ni aparece en las respuestas del agente.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REV-01.1 | 01.1 | U | Marcar una pantalla "en desarrollo" | Estado reflejado en el modelo publicado |
| T-REV-01.2 | 01.2 | I | F-INC sin decisiones | Pantallas con errores ocultas |
| T-REV-01.3 | 01.3 | A | F-LAR con una pantalla oculta | Navegar a ella en la réplica no la muestra; el agente no la menciona |

### HU-REV-02 · Edición de textos (MVP)

Como dev, quiero editar las descripciones de pantallas, campos y flujos en cada idioma, para que la explicación use el lenguaje de mi cliente.

- **CA-REV-02.1** Dado un texto generado, cuando lo edito, entonces mi versión reemplaza a la generada en ese idioma.
- **CA-REV-02.2** Dado una regeneración donde el elemento no cambió, cuando termina, entonces mi edición se conserva.
- **CA-REV-02.3** Dado una regeneración donde el elemento sí cambió, cuando termina, entonces mi edición se conserva pero queda marcada para revisar.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REV-02.1 | 02.1 | U | Editar la descripción de una pantalla en `es` | Texto editado en el modelo publicado; `en` sin cambios |
| T-REV-02.2 | 02.2 | I | Regenerar F-LAR sin cambios en esa pantalla. *Diferida: se ejecuta al cerrar H9 (D-04)* | Edición intacta |
| T-REV-02.3 | 02.3 | I | Cambiar la vista de esa pantalla y regenerar. *Diferida: se ejecuta al cerrar H9 (D-04)* | Edición intacta y marcada |

### HU-REV-03 · Pendientes antes de publicar (MVP)

Como dev, quiero ver todo lo que requiere mi atención antes de publicar, para no entregar algo que no revisé.

- **CA-REV-03.1** Dado pantallas con errores, pantallas inaccesibles, discrepancias, integraciones no disponibles y ediciones marcadas, cuando voy a empaquetar, entonces se me listan.
- **CA-REV-03.2** Dado la lista, cuando está vacía o todo tiene decisión, entonces se puede empaquetar sin advertencias.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REV-03.1 | 03.1 | I | F-INC | Lista con la ruta 500, la pantalla con error de JavaScript y la ruta inaccesible |
| T-REV-03.2 | 03.2 | I | F-LAR | Empaquetado sin advertencias |

### HU-REV-04 · Marcado manual de problemas de lógica (MVP)

Como dev, quiero marcar pantallas o acciones con un mensaje propio, para advertir sobre bugs que la herramienta no puede detectar.

- **CA-REV-04.1** Dado una pantalla o acción, cuando la marco con un mensaje, entonces el mensaje se muestra al cliente en la réplica y el agente lo menciona.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REV-04.1 | 04.1 | A | Marcar "el cálculo del total está en revisión" en una pantalla de F-LAR | El mensaje aparece en la réplica y en la respuesta del agente sobre esa pantalla |

### HU-REV-05 · Decisiones versionables (MVP)

Como dev, quiero que mis decisiones de revisión se guarden en un archivo legible, para versionarlas en git y que mi equipo las revise.

- **CA-REV-05.1** Dado mis decisiones, cuando se guardan, entonces quedan en un archivo de texto con formato documentado, independiente de la interfaz.
- **CA-REV-05.2** Dado ese archivo, cuando se vuelve a aplicar sobre el mismo modelo, entonces el resultado es idéntico.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REV-05.1 | 05.1 | U | Tomar tres decisiones | Archivo válido contra su esquema con las tres |
| T-REV-05.2 | 05.2 | U | Aplicar el archivo dos veces | Modelos publicados idénticos |
