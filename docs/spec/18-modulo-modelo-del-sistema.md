# Módulo: Modelo del sistema

**Responsabilidad:** contrato central; guarda hechos con evidencia, los reconcilia y los expone por consultas. **Paso:** 10. **Depende de:** análisis, exploración. **Lo usan:** revisión, empaquetado, servidor de réplica, agente, regeneración. *Esquema detallado pendiente: RP-07.*

### Diseño del modelo (RP-07, aprobado)

El modelo separa **entidades** (lo que existe: pantallas, campos, acciones) de **hechos** (lo que se afirma sobre ellas, con evidencia). Toda propiedad que una fuente puede discutir (tipo, obligatoriedad, reglas, acceso por rol, estado) se guarda como hecho; la entidad expone el valor reconciliado y referencia sus hechos.

**Entidades:**

| Entidad | Prefijo | Clave natural para el ID | Atributos principales |
| --- | --- | --- | --- |
| Componente | `cmp_` | ruta | lenguaje, framework, gestor de paquetes, versión |
| Rol | `rol_` | nombre | nombre, referencia a credenciales (nunca las credenciales) |
| Pantalla | `scr_` | patrón de ruta + método | título, roles con acceso, estado técnico, visibilidad, descripciones por idioma, mensaje del dev |
| Estado | `stt_` | pantalla + tipo + huella | tipo (página, modal, pestaña, menú, desplegable), huella, captura |
| Elemento | `elm_` | estado + rol accesible + nombre accesible + ordinal | tipo, rol y nombre accesibles, etiqueta, localizadores con prioridad, posición |
| Campo | `fld_` | pantalla + nombre del campo | elemento, tipo de dato, obligatoriedad, opciones, reglas |
| Regla | `rul_` | campo + tipo + parámetros | tipo (`required`, `email`, `unique`, `min`, `max`, `minLength`, `maxLength`, `pattern`, `enum`, `exists`, `custom`), parámetros, mensajes observados por idioma |
| Acción | `act_` | elemento + tipo | tipo (clic, envío, navegación, escritura, selección), destructiva, estado técnico |
| Transición | `trn_` | estado origen + acción + estado destino + rol | resultado (éxito, error de validación, error del servidor) |
| Flujo | `flw_` | rol + secuencia de transiciones | objetivo por idioma, transiciones ordenadas, origen |
| Integración | `int_` | host + tipo | tipo (OAuth, pagos, mapas, correo, SMS, almacenamiento, otro), simulada, disponible |
| Evidencia | `evd_` | tipo + referencia | tipo (código, captura, red, introspección, OpenAPI, LLM), referencia (archivo:línea, captura por ID de estado o ID de petición), hash (salvo las capturas, cuyo hash va en `evidence-index.json`) |
| Hecho | `fct_` | sujeto + predicado + valor + origen | sujeto, predicado, valor, origen, evidencias, confianza, estado (vigente o en conflicto) |
| Discrepancia | `dsc_` | hechos involucrados | hechos, valor resuelto, motivo |

**Identificadores:** prefijo + los primeros 12 caracteres hexadecimales del SHA-256 de la clave natural. Son deterministas, así que una entidad sin cambios conserva su ID entre commits (CA-MOD-05.2). Una colisión detectada detiene la etapa con error.

**Huella de estado:** hash de la estructura del árbol de accesibilidad (roles, encabezados, etiquetas y botones) excluyendo los datos (celdas de tablas, valores de campos). El nivel de detalle es un parámetro (CA-EXP-02.3).

**Confianza** (derivada del orden de fuentes de HU-MOD-02):

- **Alta:** observada en el sandbox u obtenida por introspección, o confirmada por dos fuentes distintas.
- **Media:** una sola fuente OpenAPI o de análisis estático.
- **Baja:** solo el extractor LLM.

**Almacenamiento y serialización:**

- Un archivo JSON por colección de entidades más un `manifest.json` con la versión de esquema, la clave de análisis, los conteos y el hash de cada archivo. Las capturas y registros de red van en una carpeta de evidencias.
- Las capturas se referencian por ID de estado y sus hashes se guardan en un índice de evidencias aparte (`evidence-index.json`), que no forma parte del JSON canónico (D-06).
- Serialización canónica: claves ordenadas, colecciones ordenadas por ID, UTF-8, fin de línea LF y **sin marcas de tiempo**, que van en un archivo de ejecución aparte. Así el mismo análisis produce bytes idénticos (CA-MOD-05.1) y los cambios se ven limpios en git.
- Validación con JSON Schema (draft 2020-12) al escribir y al leer.

**Versionado del esquema:** versión semántica. Un cambio menor solo agrega campos opcionales; uno mayor rompe compatibilidad. El lector acepta la misma versión mayor y rechaza una mayor superior (CA-MOD-01.3).

**Modelo publicado (el que viaja en el paquete):** se obtiene aplicando el archivo de decisiones de revisión y, por seguridad, **excluye** las pantallas ocultas y el contenido del código fuente de las evidencias: el cliente final nunca recibe código del dev ni rastro de lo oculto.

**Consultas expuestas al agente** (interfaz Go del módulo): buscar funcionalidad por texto, rol e idioma; ruta más corta entre estados para un rol; detalle de un campo con sus evidencias; estado y visibilidad de una pantalla; localizadores de un elemento.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-MOD-01 | `model`, `schemas/` | Structs de Go escritos a mano; una prueba valida la serialización contra el JSON Schema; versión de esquema como constante |
| HU-MOD-02 | `model` | Confianza calculada por una función pura a partir del rango de las fuentes |
| HU-MOD-03 | `model` | Reconciliación por rango de fuente; discrepancias como entidades propias |
| HU-MOD-04 | `model` | Grafo en memoria; ruta más corta por búsqueda en anchura filtrada por rol y visibilidad |
| HU-MOD-05 | `model` | IDs con SHA-256 de la clave natural; colecciones ordenadas por ID; codificación JSON canónica; diferencias por comparación de IDs |

**Modelo de F-LAR hecho a mano (D-04):** T-MOD-01.2, T-MOD-02.2 y T-MOD-04.1 usan `testdata/fixtures/f-lar/model.json`, escrito a mano, validado contra el esquema y verificado a mano. Al cerrar H6 se agrega una prueba que compara ese fixture con el modelo producido por la exploración real, y las diferencias se registran en la bitácora.

### HU-MOD-01 · Esquema versionado y validado (MVP)

Como desarrollador de la herramienta, quiero un modelo con esquema versionado y validado, para que los módulos se comuniquen sin ambigüedad.

- **CA-MOD-01.1** Dado un artefacto del modelo, cuando se escribe, entonces se valida contra el esquema y, si no cumple, la etapa falla con la ruta del campo inválido.
- **CA-MOD-01.2** Dado un modelo, cuando se carga, entonces declara la versión de esquema con la que fue escrito.
- **CA-MOD-01.3** Dado una versión incompatible, cuando se carga, entonces se informa y no se usa.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-MOD-01.1 | 01.1 | U | Hecho sin campo obligatorio | Error con la ruta del campo |
| T-MOD-01.2 | 01.2 | U | Modelo de F-LAR hecho a mano (`testdata/fixtures/f-lar/model.json`) | Versión de esquema presente |
| T-MOD-01.3 | 01.3 | U | Modelo con versión mayor futura | Error de compatibilidad |

### HU-MOD-02 · Hechos con evidencia y origen (MVP)

Como desarrollador de la herramienta, quiero que toda afirmación tenga evidencia y origen, para que nada se afirme sin respaldo.

Orden de las fuentes, de mayor a menor rango: observación en sandbox, introspección del framework, OpenAPI, análisis estático, extractor LLM.

- **CA-MOD-02.1** Dado cualquier hecho, cuando se guarda, entonces tiene al menos una evidencia y su origen.
- **CA-MOD-02.2** Dado una evidencia, cuando se verifica, entonces apunta a un recurso existente: archivo y línea de la copia, captura o registro de red.
- **CA-MOD-02.3** Dado el origen de un hecho, cuando se calcula su confianza, entonces depende del rango de la fuente y de cuántas fuentes lo confirman.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-MOD-02.1 | 02.1 | U | Insertar un hecho sin evidencia | Rechazado |
| T-MOD-02.2 | 02.2 | I | Modelo de F-LAR hecho a mano (`testdata/fixtures/f-lar/model.json`) | 100% de evidencias resuelven a un recurso existente |
| T-MOD-02.3 | 02.3 | U | Mismo hecho desde estático, y luego también desde observación | La confianza sube al agregar la observación |

### HU-MOD-03 · Reconciliación de fuentes (MVP)

Como desarrollador de la herramienta, quiero que las contradicciones entre fuentes se resuelvan con una regla fija, para que el resultado sea predecible.

- **CA-MOD-03.1** Dado dos hechos contradictorios, cuando se reconcilian, entonces prevalece el de mayor rango y ambos quedan como evidencia.
- **CA-MOD-03.2** Dado una contradicción, cuando se resuelve, entonces queda marcada como discrepancia para la revisión del dev.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-MOD-03.1 | 03.1 | U | Estático dice `maxLength 50`; observación dice 100 | Valor final 100; ambas evidencias presentes |
| T-MOD-03.2 | 03.2 | U | Mismo caso | Discrepancia listada |

### HU-MOD-04 · Consultas sobre el modelo (MVP)

Como desarrollador del agente, quiero consultas precisas sobre el modelo, para guiar sin inventar.

Consultas mínimas: buscar funcionalidad por texto, ruta entre dos estados para un rol, detalle de un campo, estado de una pantalla.

- **CA-MOD-04.1** Dado un estado origen, uno destino y un rol, cuando se pide la ruta, entonces se devuelve la secuencia más corta de acciones válidas para ese rol, o "sin ruta".
- **CA-MOD-04.2** Dado un campo, cuando se pide su detalle, entonces se devuelven tipo, obligatoriedad, reglas y mensajes, cada uno con su evidencia.
- **CA-MOD-04.3** Dado pantallas ocultas por el dev, cuando el agente consulta, entonces no aparecen en las rutas sugeridas.
- **CA-MOD-04.4** Dado la misma consulta sobre el mismo modelo, cuando se repite, entonces el resultado es idéntico.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-MOD-04.1 | 04.1 | U | Grafo del modelo de F-LAR hecho a mano (`testdata/fixtures/f-lar/model.json`): de inicio a "cliente creado" | Secuencia conocida y verificada a mano en el fixture |
| T-MOD-04.2 | 04.2 | U | Campo `email` del formulario de cliente | `required`, `email`, `unique` con evidencias |
| T-MOD-04.3 | 04.3 | U | Ocultar una pantalla intermedia | Ruta alternativa o "sin ruta" |
| T-MOD-04.4 | 04.4 | U | Repetir 100 veces la misma consulta | 100 resultados idénticos |

### HU-MOD-05 · Serialización determinista e identificadores estables (MVP)

Como desarrollador de la herramienta, quiero identificadores estables y serialización determinista, para comparar versiones y regenerar por partes.

- **CA-MOD-05.1** Dado el mismo análisis, cuando se serializa dos veces, entonces los archivos son idénticos byte a byte.
- **CA-MOD-05.2** Dado una pantalla que no cambió entre commits, cuando se regenera, entonces conserva su identificador.
- **CA-MOD-05.3** Dado dos modelos, cuando se comparan, entonces se listan los elementos agregados, eliminados y modificados.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-MOD-05.1 | 05.1 | U | Serializar dos veces | Hash idéntico |
| T-MOD-05.2 | 05.2 | I | Cambiar en F-LAR solo una vista | Las demás pantallas conservan su ID |
| T-MOD-05.3 | 05.3 | U | Modelos con una pantalla nueva y una eliminada | Diferencia con exactamente esos dos cambios |
