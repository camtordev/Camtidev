# Módulo: CLI y configuración

**Responsabilidad:** punto de entrada del dev; recibe el proyecto, la configuración y las credenciales del LLM. **Pasos:** 1, 2. **Depende de:** pasarela LLM, orquestador.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-CLI-01 | `llm`, `config` | Interfaz `Gateway` con adaptadores sobre `anthropic-sdk-go` y `openai-go` (URL base configurable). La key se lee solo de la variable de entorno que nombra `config.yml`. Dos modelos: `llm.model` (obligatorio, potente) y `llm.fast_model` (opcional; si falta se usa `llm.model`); las etapas que la especificación marca como de modelo barato usan `fast_model` y las marcadas como potentes, `model`. Validación con una llamada mínima al proveedor antes de iniciar etapas |
| HU-CLI-02 | `ingest` | CLI de git: `git ls-remote` resuelve ramas y tags a SHA; `git fetch` del commit a un directorio temporal, con descarga completa como respaldo si el servidor no permite pedir un SHA. Credenciales del helper o SSH del sistema, sin leerlas. Errores clasificados por código de salida y stderr |
| HU-CLI-03 | `ingest` | Commit: `git worktree add --detach` en un directorio temporal. Estado actual: copia de `git ls-files --cached --others --exclude-standard` |
| HU-CLI-04 | `config`, `schemas/` | `go.yaml.in/yaml/v3` con nodos para conservar líneas; validación con `santhosh-tekuri/jsonschema/v6`; detección de secretos por patrones |
| HU-CLI-05 | `cli` | Cobra; códigos de salida como constantes tipadas; salida `--json` validada contra su esquema en las pruebas; progreso a partir de eventos del orquestador |
| HU-CLI-06 | `i18n/`, `i18n`, `cli` | Archivos YAML de traducción embebidos con `go:embed` y cargador propio en `internal/i18n`, compartido con el servidor de réplica (D-01); prueba que compara las claves entre idiomas |

### HU-CLI-01 · Configurar el LLM (MVP)

Como dev, quiero configurar el proveedor, el modelo potente, opcionalmente un modelo barato para las etapas de menor exigencia, y la API key del LLM, para que la herramienta use mis modelos.

- **CA-CLI-01.1** Dado la API key en una variable de entorno, cuando ejecuto cualquier comando, entonces se usa y no aparece en ningún archivo escrito por la herramienta ni en sus logs.
- **CA-CLI-01.2** Dado una key rechazada por el proveedor, cuando valido la configuración, entonces termina con código de salida distinto de 0 y un mensaje que nombra al proveedor, sin iniciar ninguna etapa.
- **CA-CLI-01.3** Dado un modelo inexistente, cuando valido la configuración, entonces ocurre lo mismo que en CA-CLI-01.2.
- **CA-CLI-01.4** Dado un proveedor compatible con la API de OpenAI y su URL base, cuando ejecuto, entonces funciona sin adaptador adicional.
- **CA-CLI-01.5** Dado el proveedor Anthropic, cuando ejecuto, entonces funciona con su adaptador.
- **CA-CLI-01.6** Dado que no hay key configurada, cuando ejecuto, entonces un aviso nombra la variable de entorno esperada y `generate` solo lee el código: no construye ni arranca nada, y termina con código 0 (D-26).
- **CA-CLI-01.7** Dado que `fast_model` no está definido, cuando una etapa pide el modelo barato, entonces se usa `llm.model`.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-CLI-01.1 | 01.1 | I | Key `sk-test-SECRETO` en el entorno; generar sobre F-CMP con LLM simulado | 0 coincidencias de `sk-test-SECRETO` en todos los archivos generados y logs |
| T-CLI-01.2 | 01.2 | U | LLM simulado que responde 401 | Código de salida ≠ 0; mensaje contiene el proveedor; ninguna etapa registrada |
| T-CLI-01.3 | 01.3 | U | LLM simulado que responde "modelo no encontrado" | Igual que T-CLI-01.2 |
| T-CLI-01.4 | 01.4 | U | Servidor simulado compatible con OpenAI en una URL local | La petición llega a esa URL con el modelo configurado |
| T-CLI-01.5 | 01.5 | U | Servidor simulado con formato Anthropic | Respuesta interpretada sin error |
| T-CLI-01.6 | 01.6 | U | Entorno sin la variable | El aviso nombra la variable; la petición es de solo lectura; código de salida 0 |
| T-CLI-01.7 | 01.7 | U | `config.yml` sin `fast_model` | La etapa de exploración usa `llm.model` |

### HU-CLI-02 · Proyecto remoto en un commit, rama o tag (MVP)

Como dev, quiero indicar un repo remoto y un commit, rama o tag, para generar la réplica de esa versión exacta.

- **CA-CLI-02.1** Dado una URL y un SHA válidos, cuando genero, entonces se analiza ese commit y el SHA queda en los metadatos del resultado.
- **CA-CLI-02.2** Dado una rama o un tag, cuando genero, entonces se resuelve a un SHA y se registran ambos.
- **CA-CLI-02.3** Dado un repo privado, cuando genero, entonces se usan las credenciales de git del sistema (SSH o helper) y no se persisten.
- **CA-CLI-02.4** Dado un commit, rama o tag inexistente, cuando genero, entonces recibo un error claro y código de salida ≠ 0.
- **CA-CLI-02.5** Dado un repo inaccesible, cuando genero, entonces el error distingue entre fallo de red y fallo de autenticación.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-CLI-02.1 | 02.1 | I | Servidor git local con F-LAR; SHA conocido | Metadatos contienen ese SHA; el contenido copiado coincide con ese commit |
| T-CLI-02.2 | 02.2 | I | Rama `main` y tag `v1` en el servidor local | Metadatos con la referencia y el SHA al que apunta |
| T-CLI-02.3 | 02.3 | I | F-PRV con credenciales en el helper de git | Clonado exitoso; ningún archivo de la herramienta contiene las credenciales |
| T-CLI-02.4 | 02.4 | I | SHA inexistente | Código de salida ≠ 0; mensaje nombra la referencia |
| T-CLI-02.5 | 02.5 | I | URL a puerto cerrado; luego F-PRV sin credenciales | Dos mensajes distintos: red y autenticación |

### HU-CLI-03 · Proyecto local (MVP)

Como dev, quiero apuntar a un proyecto git local, en un commit o en su estado actual, para no tener que publicarlo.

- **CA-CLI-03.1** Dado una ruta y un commit, cuando genero, entonces mi carpeta de trabajo no se modifica.
- **CA-CLI-03.2** Dado cambios sin commitear, cuando elijo el estado actual, entonces se incluyen y el análisis se marca como no reproducible.
- **CA-CLI-03.3** Dado archivos sin seguimiento, cuando elijo el estado actual, entonces se incluyen salvo los ignorados por `.gitignore`.
- **CA-CLI-03.4** Dado una ruta que no es un repositorio git, cuando genero, entonces recibo un error claro.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-CLI-03.1 | 03.1 | I | Copia local de F-LAR; registrar `git status` y hash de todos los archivos | Antes y después idénticos |
| T-CLI-03.2 | 03.2 | I | Modificar un archivo sin commitear | El cambio está en la copia aislada; metadatos con `reproducible: false` |
| T-CLI-03.3 | 03.3 | I | Un archivo nuevo y otro ignorado | El nuevo se incluye; el ignorado no |
| T-CLI-03.4 | 03.4 | U | Carpeta sin `.git` | Código de salida ≠ 0; mensaje claro |

### HU-CLI-04 · Archivo de configuración del proyecto (MVP)

Como dev, quiero declarar en un archivo lo que la herramienta no puede deducir, para no repetirlo en cada ejecución.

Campos mínimos: roles y credenciales de prueba, rutas excluidas, comandos de seed, variables de entorno no secretas, idioma por defecto y presupuesto de tokens.

- **CA-CLI-04.1** Dado un archivo válido, cuando genero, entonces sus valores se aplican.
- **CA-CLI-04.2** Dado un archivo con errores, cuando genero, entonces el mensaje indica línea y campo, y no se inicia ninguna etapa.
- **CA-CLI-04.3** Dado un campo desconocido, cuando genero, entonces recibo una advertencia y la ejecución continúa.
- **CA-CLI-04.4** Dado un valor con forma de secreto (API key, token), cuando genero, entonces recibo una advertencia de que no debe versionarse.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-CLI-04.1 | 04.1 | U | Archivo con una ruta excluida. *Diferida: se ejecuta al cerrar H6 (D-04)* | La ruta no aparece en el plan de exploración |
| T-CLI-04.2 | 04.2 | U | Tipo inválido en la línea 7 | Mensaje con "línea 7" y el campo; ninguna etapa iniciada |
| T-CLI-04.3 | 04.3 | U | Campo `foo: 1` | Advertencia que nombra `foo`; código de salida 0 |
| T-CLI-04.4 | 04.4 | U | Valor `sk-...` en un campo | Advertencia de secreto |

### HU-CLI-05 · Comandos, códigos de salida y salida legible por máquina (MVP)

Como dev, quiero comandos claros y una salida en JSON, para usar la herramienta a mano o en CI.

Comandos mínimos (nombres provisionales): `init`, `generate`, `review`, `package`, `status`, `cost`.

- **CA-CLI-05.1** Dado `--help`, cuando lo ejecuto, entonces se listan todos los comandos con su descripción.
- **CA-CLI-05.2** Dado cualquier resultado, cuando termina, entonces el código de salida sigue la tabla documentada: 0 éxito, 1 error de uso, 2 fallo del sistema objetivo, 3 presupuesto agotado.
- **CA-CLI-05.3** Dado `--json`, cuando ejecuto, entonces la salida es JSON válido contra su esquema publicado.
- **CA-CLI-05.4** Dado una terminal interactiva, cuando genero, entonces veo la etapa en curso y el avance.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-CLI-05.1 | 05.1 | U | Ejecutar `--help` | Los 6 comandos aparecen |
| T-CLI-05.2 | 05.2 | A | Provocar cada caso: éxito en F-CMP, argumento inválido, F-INC sin arranque, presupuesto 0 | Códigos 0, 1, 2 y 3 respectivamente |
| T-CLI-05.3 | 05.3 | U | `status --json` | Valida contra el esquema |
| T-CLI-05.4 | 05.4 | U | Terminal simulada | Se imprime el nombre de cada etapa al iniciarla |

### HU-CLI-06 · Idioma (MVP)

Como dev, quiero usar la herramienta en español o inglés, y elegir el idioma por defecto del contenido generado, para entregar en el idioma de mi cliente.

- **CA-CLI-06.1** Dado el idioma configurado, cuando ejecuto, entonces mensajes y contenido generado salen en ese idioma.
- **CA-CLI-06.2** Dado los archivos de traducción, cuando se compila, entonces toda clave existe en ambos idiomas.
- **CA-CLI-06.3** Dado un idioma nuevo, cuando se agrega su archivo de traducción, entonces queda disponible sin cambiar código.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-CLI-06.1 | 06.1 | U | Idioma `en`; provocar un error conocido | Mensaje en inglés |
| T-CLI-06.2 | 06.2 | U | Comparar claves de `es` y `en` | Conjuntos idénticos |
| T-CLI-06.3 | 06.3 | U | Agregar un archivo `pt` de prueba | `pt` aparece como idioma disponible |
