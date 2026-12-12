# Módulos transversales

**Responsabilidad:** servicios que usan todos los módulos: orquestación del pipeline, acceso al LLM y observabilidad de consumo. **Pasos:** todos; el 19 en particular.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-ORQ-01 a HU-ORQ-04 | `pipeline`, `telemetry` | Etapas con manifiesto de artefactos y hashes; reanudación según los artefactos válidos existentes; `log/slog` con salida JSON y un manejador que enmascara secretos |
| HU-LLM-01 a HU-LLM-05 | `llm` | `anthropic-sdk-go` y `openai-go`; validación de salida con `santhosh-tekuri/jsonschema/v6`; reintentos con espera exponencial y variación aleatoria; tokens tomados de la respuesta del proveedor; proveedor simulado con respuestas grabadas; cada llamada pide el modelo barato (`llm.fast_model`, o `llm.model` si falta) o el potente (`llm.model`) según la etapa (D-03) |
| HU-OBS-01 a HU-OBS-03 | `telemetry` | Consumo en JSON por línea en el espacio de trabajo (CLI) y en SQLite (servidor de réplica); comando `cost` |

### Orquestador del pipeline

#### HU-ORQ-01 · Progreso y estado (MVP)

Como dev, quiero ver en qué etapa está la generación y consultar su estado, para saber cuánto falta y qué falló.

- **CA-ORQ-01.1** Dado una ejecución, cuando consulto su estado, entonces veo cada etapa como pendiente, en curso, completada o fallida, con su duración.
- **CA-ORQ-01.2** Dado una etapa fallida, cuando consulto, entonces veo el motivo y la ubicación de sus logs.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ORQ-01.1 | 01.1 | I | Generación de F-LAR en curso; consultar `status` | Estados y duraciones coherentes |
| T-ORQ-01.2 | 01.2 | I | F-INC con fallo de arranque | Motivo y ruta de logs presentes |

#### HU-ORQ-02 · Artefactos por etapa y orden de ejecución (MVP)

Como desarrollador de la herramienta, quiero que cada etapa lea y escriba artefactos versionados en un orden garantizado, para depurar y reutilizar resultados.

- **CA-ORQ-02.1** Dado una etapa, cuando termina, entonces sus artefactos quedan en el espacio de trabajo con versión de formato.
- **CA-ORQ-02.2** Dado una etapa cuyos artefactos de entrada faltan, cuando se intenta ejecutar, entonces no inicia y lo informa.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ORQ-02.1 | 02.1 | I | Generación de F-LAR | Un artefacto versionado por etapa |
| T-ORQ-02.2 | 02.2 | U | Ejecutar la exploración sin artefactos de ejecución | No inicia; mensaje con el artefacto faltante |

#### HU-ORQ-03 · Reanudación (MVP)

Como dev, quiero reanudar una ejecución interrumpida, para no repetir trabajo ni gastar tokens dos veces.

- **CA-ORQ-03.1** Dado una ejecución interrumpida, cuando la reanudo, entonces las etapas completadas no se repiten.
- **CA-ORQ-03.2** Dado una etapa interrumpida a la mitad, cuando reanudo, entonces se reinicia desde un estado limpio.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ORQ-03.1 | 03.1 | I | Matar el proceso durante la exploración y reanudar | Ingesta, análisis y ejecución no se repiten |
| T-ORQ-03.2 | 03.2 | I | Mismo caso | La exploración arranca limpia; resultado igual al de una ejecución sin interrupción |

#### HU-ORQ-04 · Logs estructurados sin secretos (MVP)

Como dev, quiero logs estructurados por etapa y sin secretos, para diagnosticar problemas sin exponer credenciales.

- **CA-ORQ-04.1** Dado cualquier evento, cuando se registra, entonces el log incluye fecha, nivel, etapa y mensaje en formato JSON por línea.
- **CA-ORQ-04.2** Dado un valor con forma de secreto, cuando se registra, entonces se enmascara.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ORQ-04.1 | 04.1 | U | Registrar un evento | Línea JSON válida con los cuatro campos |
| T-ORQ-04.2 | 04.2 | U | Registrar un mensaje que contiene `sk-test-SECRETO` | El texto aparece enmascarado |

### Pasarela LLM

#### HU-LLM-01 · Proveedores intercambiables (MVP)

Como desarrollador de la herramienta, quiero una interfaz única para todos los proveedores, para cambiar de proveedor sin tocar los módulos.

- **CA-LLM-01.1** Dado un módulo que usa el LLM, cuando se cambia de proveedor en la configuración, entonces el módulo funciona sin cambios de código.
- **CA-LLM-01.2** Dado un modelo local compatible con OpenAI, cuando se configura, entonces funciona igual que uno remoto.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-LLM-01.1 | 01.1 | U | Misma llamada con los adaptadores OpenAI y Anthropic simulados | Mismo resultado normalizado |
| T-LLM-01.2 | 01.2 | I | Servidor local compatible con OpenAI | Llamada exitosa |

#### HU-LLM-02 · Salida estructurada validada (MVP)

Como desarrollador de la herramienta, quiero que toda respuesta del LLM se valide contra un esquema, para que ningún módulo reciba datos mal formados.

- **CA-LLM-02.1** Dado una respuesta que no cumple el esquema, cuando se valida, entonces se reintenta hasta un máximo configurable.
- **CA-LLM-02.2** Dado que se agotan los reintentos, cuando ocurre, entonces el módulo recibe un error tipado, nunca datos inválidos.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-LLM-02.1 | 02.1 | U | LLM simulado: JSON inválido y luego válido | 2 llamadas; resultado válido |
| T-LLM-02.2 | 02.2 | U | LLM simulado: siempre inválido; máximo 3 | 3 llamadas; error tipado |

#### HU-LLM-03 · Presupuesto (MVP)

Como dev, quiero un presupuesto por ejecución y por etapa, para que el costo sea predecible.

- **CA-LLM-03.1** Dado un presupuesto alcanzado, cuando se intenta otra llamada, entonces se corta, se informa la etapa y la CLI termina con código 3.
- **CA-LLM-03.2** Dado el presupuesto, cuando se consume, entonces se cuentan los tokens de entrada y de salida.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-LLM-03.1 | 03.1 | I | Presupuesto de 100 tokens | Corte; etapa informada; código 3 |
| T-LLM-03.2 | 03.2 | U | LLM simulado con conteos conocidos | Suma exacta de entrada y salida |

#### HU-LLM-04 · Errores del proveedor (MVP)

Como dev, quiero que los errores temporales del proveedor se manejen solos, para que una caída momentánea no arruine la generación.

- **CA-LLM-04.1** Dado un límite de tasa (429) o un error 5xx, cuando ocurre, entonces se reintenta con espera creciente hasta un máximo.
- **CA-LLM-04.2** Dado un tiempo de espera agotado, cuando ocurre, entonces se reintenta según la misma política.
- **CA-LLM-04.3** Dado reintentos agotados, cuando ocurre, entonces el error indica proveedor, causa y número de intentos.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-LLM-04.1 | 04.1 | U | LLM simulado: 429, 429, éxito | Éxito tras 3 intentos con esperas crecientes |
| T-LLM-04.2 | 04.2 | U | LLM simulado con demora mayor al límite | Reintento registrado |
| T-LLM-04.3 | 04.3 | U | Siempre 503 | Error con proveedor, causa y conteo |

#### HU-LLM-05 · Proveedor simulado para pruebas (MVP)

Como desarrollador de la herramienta, quiero un proveedor simulado determinista, para que las pruebas U, I y A no dependan de un LLM real.

- **CA-LLM-05.1** Dado respuestas grabadas, cuando se repite un prompt, entonces devuelve siempre la misma respuesta.
- **CA-LLM-05.2** Dado una configuración de fallos, cuando se usa, entonces puede devolver errores, JSON inválido o demoras.
- **CA-LLM-05.3** Dado un prompt sin respuesta grabada, cuando se usa, entonces la prueba falla de forma explícita.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-LLM-05.1 | 05.1 | U | Mismo prompt 10 veces | 10 respuestas idénticas |
| T-LLM-05.2 | 05.2 | U | Configurar cada tipo de fallo | Cada fallo se reproduce |
| T-LLM-05.3 | 05.3 | U | Prompt desconocido | Error explícito |

#### HU-LLM-06 · Caché de prompts del proveedor (posterior al MVP)

Como dev, quiero aprovechar la caché de prompts del proveedor cuando exista, para reducir el costo del contexto fijo. Sus criterios y pruebas se definen cuando entre en alcance.

### Observabilidad y costos

#### HU-OBS-01 · Registro de consumo (MVP)

Como dev, quiero que se registre cada llamada al LLM, para saber cuánto cuesta generar y cuánto cuesta cada cliente (RF14).

- **CA-OBS-01.1** Dado una llamada durante la generación, cuando ocurre, entonces se registran etapa, modelo, tokens de entrada y salida.
- **CA-OBS-01.2** Dado una llamada del agente, cuando ocurre, entonces se registra con su sesión de cliente.
- **CA-OBS-01.3** Dado precios configurados por modelo, cuando se registra, entonces se calcula el costo estimado.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-OBS-01.1 | 01.1 | I | Generación de F-LAR con LLM simulado | Un registro por llamada con los cuatro datos |
| T-OBS-01.2 | 01.2 | A | Dos sesiones con preguntas | Registros separados por sesión |
| T-OBS-01.3 | 01.3 | U | Precio de prueba por millón de tokens | Costo calculado exacto |

#### HU-OBS-02 · Consulta de consumo (MVP)

Como dev, quiero consultar el consumo por etapa, por sesión y por período, para controlar mi gasto.

- **CA-OBS-02.1** Dado registros existentes, cuando ejecuto `cost`, entonces veo totales por etapa, por sesión y por día.
- **CA-OBS-02.2** Dado `--json`, cuando consulto, entonces la salida es válida contra su esquema.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-OBS-02.1 | 02.1 | U | Registros sintéticos conocidos | Totales exactos |
| T-OBS-02.2 | 02.2 | U | `cost --json` | Valida contra el esquema |

#### HU-OBS-03 · Alertas de consumo (MVP)

Como dev, quiero un aviso cuando el consumo se acerque al límite, para reaccionar antes de que el agente deje de responder.

- **CA-OBS-03.1** Dado un umbral configurable (por defecto 80% del límite diario), cuando se alcanza, entonces se registra una advertencia y aparece en `status`.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-OBS-03.1 | 03.1 | U | Límite 10; consumo 8 | Advertencia registrada y visible en `status` |
