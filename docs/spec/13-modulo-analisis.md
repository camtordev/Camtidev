# Módulo: Análisis

**Responsabilidad:** detectar el stack y extraer rutas, pantallas, campos y validaciones como hechos con evidencia. **Pasos:** 4, 8. **Depende de:** ingesta; la introspección depende además de ejecución.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-ANA-01 | `analysis`, `adapters/` | Reglas portadas de specfy/stack-analyser a YAML; detección por archivos, dependencias y lockfiles; la evidencia es la ruta del archivo |
| HU-ANA-02 | `analysis`, `execution` | Cada adaptador declara su comando o endpoint de introspección (por ejemplo `php artisan route:list --json`), ejecutado dentro del contenedor con la API de Docker |
| HU-ANA-03 | `analysis` | Búsqueda de archivos OpenAPI conocidos y de endpoints declarados por el adaptador; validación antes de importar |
| HU-ANA-04 | `analysis`, `adapters/` | `tree-sitter/go-tree-sitter` con consultas `.scm` por framework y un YAML que mapea capturas a hechos |
| HU-ANA-05 | `analysis`, `llm` | Selección de archivos sin cobertura de reglas; salida estructurada con esquema; modelo barato; presupuesto de etapa |
| HU-ANA-06 | `analysis`, `adapters/` | Adaptadores cargados en tiempo de ejecución desde `adapters/` y desde una carpeta del usuario, validados con su esquema. **Límite:** las gramáticas de tree-sitter se compilan en el binario (cgo), así que un framework nuevo de un lenguaje ya soportado no requiere recompilar, pero un lenguaje nuevo sí |

### HU-ANA-01 · Detección de stack (MVP)

Como dev, quiero que se detecte el stack automáticamente, para no tener que describirlo.

- **CA-ANA-01.1** Dado un proyecto con varios componentes, cuando se detecta el stack, entonces cada componente se reporta con su carpeta, lenguaje, framework, gestor de paquetes y versión.
- **CA-ANA-01.2** Dado una base de datos declarada en dependencias, configuración o compose, cuando se detecta, entonces se reporta su motor.
- **CA-ANA-01.3** Dado cada tecnología detectada, cuando se reporta, entonces incluye el archivo que la evidencia.
- **CA-ANA-01.4** Dado una tecnología no reconocida, cuando se detecta, entonces se marca como desconocida, sin adivinar, y se ofrece declararla en el archivo de configuración.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ANA-01.1 | 01.1 | U | F-RS | Dos componentes: React con npm y Spring con su gestor, cada uno con su carpeta |
| T-ANA-01.2 | 01.2 | U | F-LAR y F-RS | Motor de base de datos correcto en cada uno |
| T-ANA-01.3 | 01.3 | U | F-LAR | Cada tecnología apunta a un archivo existente (p. ej. `composer.json`) |
| T-ANA-01.4 | 01.4 | U | F-UNK | Componente marcado `desconocido`; mensaje sugiere declararlo |

### HU-ANA-02 · Introspección de rutas en ejecución (MVP)

Como dev, quiero que las rutas se obtengan del propio framework en ejecución, para tener la lista exacta.

- **CA-ANA-02.1** Dado un framework cuyo adaptador declara un comando o endpoint de introspección, cuando el sistema está corriendo, entonces se obtienen todas las rutas con método, URI, middleware y controlador.
- **CA-ANA-02.2** Dado un framework sin introspección disponible, cuando se analiza, entonces se usan las rutas del análisis estático y se marcan con su origen.
- **CA-ANA-02.3** Dado que la introspección falla, cuando ocurre, entonces se registra el error y se continúa con el análisis estático.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ANA-02.1 | 02.1 | I | F-LAR corriendo | El número de rutas en el modelo coincide con `php artisan route:list --json` |
| T-ANA-02.2 | 02.2 | I | F-RS sin endpoint de introspección | Rutas presentes con origen `estatico` |
| T-ANA-02.3 | 02.3 | I | F-LAR con el comando de introspección forzado a fallar | Error registrado; rutas obtenidas por análisis estático |

### HU-ANA-03 · Importación de OpenAPI (MVP)

Como dev, quiero que se aproveche un documento OpenAPI si mi proyecto ya lo tiene, para no extraer dos veces lo mismo. *Decidido en RP-12: no se instalan generadores; solo se importan si el proyecto ya los tiene, para no alterar el código que ejecuta la réplica.*

- **CA-ANA-03.1** Dado un documento OpenAPI en el repo o expuesto por el sistema en ejecución, cuando se analiza, entonces se importan sus parámetros, tipos y restricciones con origen `openapi`.
- **CA-ANA-03.2** Dado que no existe, cuando se analiza, entonces no falla y se registra la ausencia.
- **CA-ANA-03.3** Dado un documento inválido, cuando se importa, entonces se descarta con una advertencia.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ANA-03.1 | 03.1 | U | Documento OpenAPI de prueba con un campo `required` y `maxLength: 50` | Ambas restricciones en el modelo con origen `openapi` |
| T-ANA-03.2 | 03.2 | U | F-LAR sin OpenAPI | Sin error; ausencia registrada |
| T-ANA-03.3 | 03.3 | U | Documento con sintaxis rota | Advertencia; ningún hecho importado |

### HU-ANA-04 · Análisis estático declarativo (MVP)

Como dev, quiero que se extraigan rutas, formularios y validaciones del código, para tener información aunque el sistema no exponga nada.

Cubre: rutas por anotaciones o archivos, reglas de backend (p. ej. `rules()` de FormRequest, Bean Validation), formularios y reglas de frontend (atributos HTML, esquemas Zod o Yup).

- **CA-ANA-04.1** Dado un framework con adaptador, cuando se analiza, entonces se extraen sus rutas y reglas de validación.
- **CA-ANA-04.2** Dado cada hecho extraído, cuando se guarda, entonces incluye archivo y línea.
- **CA-ANA-04.3** Dado un archivo que no se puede parsear, cuando se analiza, entonces se registra y el análisis continúa.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ANA-04.1a | 04.1 | U | F-LAR | Reglas `required`, `email` y `unique` del FormRequest en el modelo |
| T-ANA-04.1b | 04.1 | U | F-RS | Anotaciones de Bean Validation y atributos `required` del formulario React en el modelo |
| T-ANA-04.2 | 04.2 | U | F-LAR | Cada hecho apunta a archivo y línea existentes |
| T-ANA-04.3 | 04.3 | U | F-LAR con un archivo corrupto | Archivo registrado como no parseable; resto de hechos presentes |

### HU-ANA-05 · Extractor LLM de respaldo (MVP)

Como dev, quiero que lo que ninguna regla cubre lo extraiga el LLM, para no perder información, sabiendo que es menos confiable.

- **CA-ANA-05.1** Dado archivos relevantes sin regla aplicable, cuando se analiza, entonces solo esos archivos se envían al LLM.
- **CA-ANA-05.2** Dado la respuesta del LLM, cuando se valida, entonces solo se aceptan hechos que cumplen el esquema y quedan con confianza baja.
- **CA-ANA-05.3** Dado el presupuesto de la etapa, cuando se alcanza, entonces se detiene la extracción y se reporta qué quedó sin analizar.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ANA-05.1 | 05.1 | U | F-UNK con LLM simulado que registra las peticiones | Solo archivos sin regla en las peticiones |
| T-ANA-05.2 | 05.2 | U | LLM simulado que devuelve un hecho válido y otro inválido | Solo el válido en el modelo, con confianza `baja` |
| T-ANA-05.3 | 05.3 | U | Presupuesto de 1 llamada y 3 archivos | 1 llamada; 2 archivos reportados como pendientes |

### HU-ANA-06 · Reglas extensibles por la comunidad (MVP)

Como contribuidor, quiero agregar soporte para un framework con archivos de reglas, para extender la herramienta sin recompilarla.

- **CA-ANA-06.1** Dado un archivo de reglas nuevo en la carpeta de adaptadores, cuando se analiza, entonces se aplica sin recompilar.
- **CA-ANA-06.2** Dado un archivo de reglas inválido, cuando se carga, entonces el error indica archivo y ubicación, y los demás adaptadores siguen funcionando.
- **CA-ANA-06.3** Dado un adaptador, cuando se carga, entonces declara su versión y los frameworks que cubre.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ANA-06.1 | 06.1 | I | Agregar un adaptador para F-UNK con el binario ya compilado | F-UNK deja de ser `desconocido` y sus rutas se extraen |
| T-ANA-06.2 | 06.2 | U | Adaptador con una consulta mal formada | Error con archivo y ubicación; F-LAR se sigue analizando |
| T-ANA-06.3 | 06.3 | U | Listar adaptadores | Cada uno con versión y frameworks |
