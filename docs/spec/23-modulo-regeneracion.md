# Módulo: Regeneración

**Responsabilidad:** actualizar la réplica ante un commit nuevo reprocesando solo lo que cambió, y reportar las diferencias. **Paso:** 18. **Depende de:** ingesta (clave), modelo del sistema (identificadores estables y diferencias), revisión (decisiones), orquestador (caché).

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-REG-01 a HU-REG-04 | `regen`, `model`, `pipeline` | Caché por clave de análisis; `git diff --name-only` entre SHAs; mapeo de archivos a pantallas por las evidencias del modelo; diferencias de modelos por IDs estables; reaplicación de `review.yml` |

### HU-REG-01 · Reutilización total sin cambios (MVP)

Como dev, quiero que regenerar sin cambios no cueste nada, para poder hacerlo sin pensar.

- **CA-REG-01.1** Dado la misma clave de análisis, cuando regenero, entonces se reutiliza el resultado: 0 tokens, sin explorar de nuevo y con salida idéntica.
- **CA-REG-01.2** Dado una opción de regeneración forzada, cuando la uso, entonces se ignora la caché.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REG-01.1 | 01.1 | A | Generar F-LAR dos veces | Segunda ejecución: 0 llamadas al LLM, 0 navegaciones, modelo idéntico |
| T-REG-01.2 | 01.2 | A | Repetir con regeneración forzada | Exploración completa registrada |

### HU-REG-02 · Regeneración incremental (MVP)

Como dev, quiero que tras un commit nuevo solo se reprocese lo afectado, para ahorrar tiempo y tokens.

- **CA-REG-02.1** Dado archivos cambiados, cuando regenero, entonces se identifican las pantallas afectadas a partir de la evidencia del modelo (archivos, rutas y componentes).
- **CA-REG-02.2** Dado las pantallas afectadas, cuando regenero, entonces solo esas, y las que dependen de ellas, se analizan y exploran de nuevo.
- **CA-REG-02.3** Dado un cambio en dependencias, migraciones o configuración global, cuando regenero, entonces se reprocesa todo.
- **CA-REG-02.4** Dado un cambio que no se puede asociar con certeza a pantallas, cuando regenero, entonces se reprocesa todo, por precaución.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REG-02.1 | 02.1 | U | Cambiar la vista de clientes en F-LAR | Pantallas afectadas: solo las de clientes |
| T-REG-02.2 | 02.2 | A | Mismo cambio | Solo esas pantallas se exploran; el resto se reutiliza |
| T-REG-02.3 | 02.3 | A | Agregar una migración | Reprocesamiento completo |
| T-REG-02.4 | 02.4 | A | Cambiar un archivo de utilidades compartido sin evidencia asociada | Reprocesamiento completo |

### HU-REG-03 · Conservar decisiones de revisión (MVP)

Como dev, quiero que mis decisiones de revisión sobrevivan a la regeneración, para no repetir mi trabajo.

- **CA-REG-03.1** Dado el archivo de decisiones, cuando regenero, entonces se vuelve a aplicar sobre el modelo nuevo.
- **CA-REG-03.2** Dado una decisión sobre un elemento que ya no existe, cuando regenero, entonces queda reportada como huérfana.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REG-03.1 | 03.1 | A | Ocultar una pantalla, cambiar otra y regenerar | La pantalla sigue oculta |
| T-REG-03.2 | 03.2 | A | Eliminar del código una pantalla con decisión y regenerar | Decisión listada como huérfana |

### HU-REG-04 · Reporte de cambios entre versiones (MVP)

Como dev, quiero un reporte de qué cambió entre dos versiones, para revisar solo lo nuevo antes de publicar.

- **CA-REG-04.1** Dado dos versiones, cuando regenero, entonces se listan pantallas, campos, validaciones y flujos agregados, eliminados y modificados.
- **CA-REG-04.2** Dado los cambios, cuando se reportan, entonces se agregan a los pendientes de revisión (HU-REV-03).

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-REG-04.1 | 04.1 | A | Agregar un campo con regla `required` y regenerar | Reporte con el campo y la regla nuevos |
| T-REG-04.2 | 04.2 | A | Mismo caso | El cambio aparece en los pendientes de revisión |
