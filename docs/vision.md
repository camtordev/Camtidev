# Visión de Camtidev

Documento de visión y objetivos posteriores al MVP. No cambia el alcance actual: primero se termina el MVP
completo (D-14, `docs/plan-de-implementacion.md`) y se valida con proyectos reales; lo de aquí se planifica
después, con lo aprendido.

## 1. La idea en una frase

Camtidev genera, desde el código de un sistema web y su ejecución, un **mapa del sistema**: un gemelo funcional
que sabe cómo funciona el software (pantallas, flujos, reglas, roles, datos) con evidencia verificable. Sobre ese
mapa se montan capacidades: guiar a usuarios, generar y ejecutar pruebas, documentar y consultar el sistema.

## 2. El mapa del sistema

Evolución del "modelo del sistema" actual (`docs/spec/18-modulo-modelo-del-sistema.md`) hacia un formato
estándar, versionado, comparable entre versiones y firmable.

| Capa | Qué describe |
| --- | --- |
| Estructura | Pantallas, estados, elementos, campos |
| Comportamiento | Acciones, transiciones, flujos por rol |
| Reglas | Validaciones con sus mensajes reales |
| Acceso | Roles y permisos |
| Datos | Esquema de la base más su significado de negocio (capa semántica) |
| Integraciones | Servicios externos |
| Evidencia | De dónde sale cada afirmación (código, captura, petición) |
| Ejecución | Cómo levantar el sistema (la receta) |

El mapa expone **funciones** que cualquier chatbot o agente puede usar (por ejemplo, como servidor MCP):
explicar una pantalla, cómo hacer algo con un rol, validar un campo, generar pruebas, comparar versiones y
consultar métricas con permisos.

## 3. Capacidades

| Capacidad | Qué hace |
| --- | --- |
| Guía | Chatbot que explica y guía paso a paso con resaltado (lo que construye el MVP) |
| Pruebas | Pruebas derivadas del mapa: una por flujo, valores válidos/inválidos/límite por regla, accesos por rol; exportables a formatos estándar |
| Regresión | Comparar el mapa de cada versión con la anterior y avisar qué cambió o se rompió |
| Reportes | Responder preguntas sobre datos reales mediante una capa semántica, de solo lectura y con permisos por rol |
| Documentación | Manual de usuario y documentación técnica siempre al día |
| Impacto | Qué pantallas, flujos y pruebas afecta un cambio |

Dónde vive el chatbot: en la réplica (capacitación), en la app real en producción (soporte) y en herramientas
internas (QA, soporte, ventas).

## 4. Objetivo: un LLM propio y pequeño

**Objetivo:** contar con un modelo propio, pequeño y abierto, que lea el mapa y atienda el chatbot sin depender de
un proveedor externo. El modelo grande queda como respaldo.

**Por qué:**
- **Privacidad:** el modelo corre en el servidor del cliente; ni las preguntas ni los datos salen de ahí. Es
  requisito para los reportes con datos reales y para clientes con datos sensibles.
- **Adopción:** sin costo por pregunta ni necesidad de una API key, más gente puede probar el sistema.
- **Costo y latencia:** casi nulos por pregunta; funciona sin conexión.
- **Diferenciación:** un modelo especializado en "entender mapas de sistemas" es un activo propio de la empresa.

**Por qué es viable:** el mapa hace el trabajo pesado. El modelo solo entiende la pregunta, elige la función del
mapa y redacta la respuesta citando evidencia. Es una tarea acotada, adecuada para un modelo pequeño ajustado.

**Lo que ya está preparado en el código:**
- Pasarela LLM intercambiable (ADR-010) con adaptador compatible con OpenAI y URL base configurable
  (CA-LLM-01.2): un modelo local servido con un servidor compatible se conecta solo con configuración.
- Dos niveles de modelo (D-03): `llm.fast_model` puede ser el modelo local y `llm.model` el grande de respaldo.
- El agente descarta toda afirmación sin referencia al mapa y se abstiene (HU-AGE-04): la red de seguridad sirve
  también para un modelo pequeño.

**Ruta:**
1. Lanzar con un modelo grande y registrar, con consentimiento y anonimizado, preguntas, funciones usadas y
   respuestas.
2. Convertirlo, junto con las pruebas E existentes (0 afirmaciones sin evidencia, abstención correcta, idioma), en
   un conjunto de evaluación propio.
3. Ajustar un modelo abierto pequeño sobre esas trazas: elegir la función correcta del mapa y redactar en español
   e inglés.
4. Usarlo como modelo por defecto, con el grande de respaldo cuando la llamada sea inválida o la confianza baja.
5. Distribuirlo junto con el servidor de réplica para instalaciones en el servidor del cliente.

**Criterios de éxito (a fijar con mediciones, como RP-09):** iguala al modelo grande en el conjunto de evaluación
(0 afirmaciones sin evidencia, abstenciones correctas, idioma correcto), corre en hardware modesto (CPU con modelo
cuantizado o una GPU pequeña) y responde en tiempos aceptables.

**Riesgos:** calidad en español (elegir un modelo base bueno en español), licencia de los pesos (uso comercial),
hardware, y reentrenamiento cuando cambie el formato del mapa.

## 5. Formato portable

Objetivo: que cualquiera pueda ejecutar la réplica con un archivo y un comando, como con Docker.

- **`Camtifile`** en el repo del dev: un solo archivo declarativo que reemplaza a `config.yml`, `recipe.yml` y
  `review.yml`.
- **Archivo `.camti`**: artefacto OCI con el mapa publicado, la plantilla de datos, las imágenes por digest y la
  configuración de ejecución; se distribuye por cualquier registro OCI o como un solo archivo, y se firma.
- **Un binario** con `build`, `run`, `push`, `pull`, `inspect` y `verify`; el servidor de réplica sigue siendo una
  imagen separada y mínima por seguridad.
- Niveles: con Docker o Podman (viable), ejecutable autocontenido (viable), sin Docker con microVMs o WebAssembly
  (investigación; ADR-004 lo descartó para el MVP).
- Requiere decisiones nuevas sobre ADR-017, ADR-018 y ADR-022, y un ADR para el formato.

## 6. Datos reales: principios para los reportes

En el MVP Camtidev nunca toca datos reales (AM-10). Los reportes se diseñan como producto aparte con estas reglas:
capa semántica (el LLM elige métricas definidas; no escribe SQL libre), conector de solo lectura instalado del lado
del cliente, permisos por rol heredados del mapa, datos personales enmascarados por defecto, auditoría de cada
consulta y límites de volumen. El LLM propio (sección 4) es parte de esta garantía de privacidad.

## 7. Empresa

- **Propuesta:** conectar el repositorio y obtener, sin configurar a mano, un asistente que conoce el sistema,
  pruebas automáticas y documentación que no se desactualiza.
- **Clientes, en orden:** agencias y desarrollo a medida; empresas con SaaS (onboarding y soporte); equipos de QA;
  empresas con sistemas internos heredados.
- **Modelo:** formato del mapa y extractor básico abiertos; de pago la plataforma hospedada, el chatbot en
  producción, las pruebas y la regresión, el conector de datos con auditoría y la versión empresarial instalable
  (`ee/`, ADR-002). El LLM propio permite un plan gratuito o local que facilite probar el sistema.
- **Diferencia:** el mapa se genera solo, desde código y ejecución, con evidencia, y alimenta todas las
  capacidades a la vez.
- **Riesgos:** fidelidad del mapa en cualquier stack, seguridad de datos y de ejecución de código ajeno, costo de
  LLM (mitigado por el modelo propio), y alcance excesivo.

## 8. Orden de objetivos

1. Terminar el MVP completo y validarlo con proyectos reales (H10).
2. Especificar el formato del mapa v1 (incluida la capa de datos) y exponer sus funciones (MCP).
3. Capacidad de pruebas y regresión.
4. LLM propio y pequeño: registro de trazas, conjunto de evaluación, ajuste y despliegue local.
5. Formato portable `.camti` y binario único.
6. Reportes con datos reales, con el LLM propio y la capa semántica.
7. Chatbot en la app en producción.
