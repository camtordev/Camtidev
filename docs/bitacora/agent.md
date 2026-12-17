# Módulo `agent` (paso 4 del MVP reducido)

Agente explicador de la réplica: responde dudas de uso y guía paso a paso usando solo el modelo del
sistema (ADR-009). Historias HU-AGE-01, 03, 04, 08 y 10 (esta última junto con `replica` y
`web/widget`). HU-AGE-02, 05, 06, 07 y 09 quedan fuera del MVP reducido.

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-AGE-01.1 | A | pasa (F-DEMO) | `TestReplicaFDemo/T-AGE-01.1…` (+ U `TestAGE01_1_GuideStepsAreTheGraphPath` con F-LAR) |
| T-AGE-01.2 | A | pasa (F-DEMO) | `TestReplicaFDemo/…T-AGE-01.2…` (+ U `TestAGE01_2_EveryStepHighlightsAModelElement`) |
| T-AGE-01.3 | A | pasa (F-DEMO) | `TestReplicaFDemo/T-AGE-01.3…` |
| T-AGE-03.1 | A | pasa (F-DEMO; mensajes reales verificados con F-LAR en U) | `TestReplicaFDemo/T-AGE-03.1…`, `TestAGE03_1_FieldDataHasRequiredRulesAndMessages` |
| T-AGE-03.2 | A | pasa (campo Teléfono) | `TestReplicaFDemo/T-AGE-03.2…`, `TestAGE03_2_SelectionResolvesToTheField` |
| T-AGE-03.3 | A | pasa | `TestReplicaFDemo/T-AGE-03.3…`, `TestAGE03_3_ScreenDescriptionIncludesDevEdits` |
| T-AGE-04.1 | U | pasa | `TestAGE04_1_ClaimWithoutReferenceIsReplacedByAbstention`, `TestAGE04_1_HiddenScreenIsNotAValidReference` |
| T-AGE-04.2 | A | pasa | `TestReplicaFDemo/T-AGE-04.2…`, `TestAGE04_2_NoEvidenceSaysItDoesNotKnow` |
| T-AGE-04.3 | E | no ejecutable en la sesión (sin API key) | `TestAGE04_3_EvidenceAndAbstention` (`-tags eval`) |
| T-AGE-08.1 a 08.3 | E | no ejecutables en la sesión (sin API key) | `TestAGE08_1_…`, `TestAGE08_2_…`, `TestAGE08_3_…` (`-tags eval`); U de apoyo en verde |
| T-AGE-10.1 | A | pasa | `TestReplicaFDemo/T-AGE-10.1…` |
| T-AGE-10.2 | U | pasa | `internal/replica` `TestAGE10_2_WidgetResourceHasRestrictiveCSP` |

- Extra U: `TestAGE01_GuideWithoutRouteOrCurrentScreen`, `TestAGE08_ToolsOnlyReadTheModel` (bucle de
  herramientas), `TestAGE08_ToolOutputWithoutToolAbstains`, `TestAGE_EmptyQuestionAndUnavailable`,
  `TestAGE_NewValidatesRoleAndDeps`, `TestAGE_MatchScreen`. También `TestAGE06_1_AnswerLanguage`
  (`-tags eval`, no ejecutable).
- Mutación verificada: sin el chequeo de referencias falla T-AGE-04.1.
- JSON: `pruebas/HU-AGE-01.json`, `HU-AGE-03.json`, `HU-AGE-04.json`, `HU-AGE-08.json`, `HU-AGE-10.json`.

## Paquetes y archivos

- `internal/agent/`: `doc.go`, `agent.go` (interfaz `Agent`, `Config`, `Deps`, `New`), `question.go`
  (pregunta, eventos y respuesta), `graph.go` (índice del modelo sin pantallas ocultas, estado actual,
  `MatchScreen`), `data.go` (datos de la app para el LLM), `prompt.go` (instrucciones, esquema de
  salida, `Request`), `tools.go` (herramientas de solo lectura), `route.go` (ruta más corta),
  `ask.go` (bucle, verificación, abstención, pasos), `unavailable.go`; pruebas `*_test.go` y
  `eval_test.go` (`//go:build eval`).

## API exportada

- `Agent.Ask(ctx, Question, Emit) error`: emite `status` y luego `answer` o `error`.
- `New(Config{Role, Lang, MaxToolRounds}, Deps{Model, Gateway, Translator, Logger}) (*Guide, error)`.
- `(*Guide).Ask`; `(*Guide).Request(Question) (llm.Request, error)`: primera petición al LLM (las
  pruebas la usan para grabar respuestas del proveedor simulado).
- `Unavailable{Translator, Lang}`: agente sin LLM (sin API key); responde «no disponible».
- `MatchScreen(m, path) (model.Screen, bool)`: pantalla GET cuyo patrón de ruta coincide (también la
  usa `replica`).
- Tipos: `Question{Text, Path, Selection}`, `Selection{Role, Name, Field}`, `Event{Type, Message,
  Answer}`, `EventType` (`EventStatus`, `EventAnswer`, `EventError`), `Answer{Kind, Text, Refs, Steps}`,
  `Step{Element, Name, Text, Screen, Route, Locators}`, `Kind` (`KindGuide`, `KindExplain`,
  `KindUnknown`, `KindRefuse`, `KindOutOfScope`, `KindNoRoute`, `KindUnavailable`), `Emit`,
  `Translator`; constantes `Stage`, `DefaultMaxToolRounds`, `Tool*`; errores `ErrInvalidConfig`,
  `ErrEmptyQuestion`.

## Integraciones

- `model`: `NewQuery` (`SearchFeatures`, `ShortestPath`, `FieldDetail`, `ElementLocators`) y lectura
  directa de pantallas, estados, elementos y campos visibles. Prueba: U con F-LAR y A con F-DEMO.
- `llm`: `Gateway.Complete` con esquema (salida estructurada validada por la pasarela), etapa `agent`,
  modelo potente. Pruebas con `llmtest`.
- `replica`: sirve `Ask` por SSE; `web/widget` muestra la respuesta y resalta los pasos.

## Decisiones (dentro del margen de la especificación)

- El LLM elige el tipo de respuesta y el destino; los pasos los calcula el agente con
  `ShortestPath` desde el estado de la página actual, así cada paso es una transición del grafo y
  resalta un elemento del modelo (CA-AGE-01.1, 01.2). El texto de cada paso es fijo por tipo de
  acción y usa la etiqueta real del elemento.
- Datos de cada pregunta: pantalla actual (descripción en el idioma del despliegue, mensaje del dev,
  campos con `FieldDetail`, elementos del estado), elemento seleccionado y hasta 5 coincidencias de
  `SearchFeatures` con las palabras significativas de la pregunta. Todo va como JSON dentro de
  `<question>`, `<app_data>` y `<tool_result>`; `json.Marshal` escapa `<`, `>` y `&`, así que el
  texto de la app no puede cerrar un delimitador (CA-AGE-08.1).
- Bucle de herramientas: el LLM puede pedir hasta 4 consultas de solo lectura (`search_features`,
  `shortest_path`, `field_detail`, `screen_status`, `element_locators`); al pasar el límite, abstención.
- Verificación (CA-AGE-04.1): al menos una afirmación; cada una con refs; cada ref y el destino de una
  guía deben ser IDs visibles del modelo (pantallas ocultas y sus estados, elementos, campos y reglas
  no cuentan). Si algo falla, la respuesta completa se reemplaza por «No lo sé…».
- `refuse` y `out_of_scope` se responden con textos fijos traducidos, nunca con texto del LLM.
- Estado actual: entre los estados de la pantalla, el observado para el rol (`observed_by:<rol>`),
  luego el que tiene transiciones del rol, luego el menor ID.
- El rol del agente sale de la sesión del enlace cuando hay sesiones por enlace (HU-REP-03), si no de
  la configuración del despliegue (`role`), o el primero del modelo.

## Problemas

- T-AGE-01.1 nombra «cliente creado» y T-AGE-03.1 «el mensaje real»: en F-DEMO la exploración del MVP
  no envía formularios (HU-EXP-03 fuera del MVP), así que el modelo no tiene ese estado ni mensajes
  observados. La A llega al formulario y verifica obligatoriedad y reglas; los mensajes se verifican
  con F-LAR en U.
- Las pruebas E esperan la API key del dev.

## Visibilidad, idioma, límites e historial (HU-AGE-05, 06, 07, 09; HU-OBS-01)

Hecho:

- HU-AGE-05: `blocked.json` ahora guarda también el título de cada pantalla oculta. Si la pregunta
  nombra un título oculto (4 letras o más) que ninguna pantalla visible comparte, el agente responde
  con el texto fijo `agent.hidden` sin llamar al LLM, así no describe nada de la pantalla. Las
  respuestas que citan una pantalla con advertencia o «en desarrollo» empiezan con el mensaje del dev
  (`> mensaje`). 05.3 ya lo cubría `ShortestPath` sin pantallas ocultas.
- HU-AGE-06: `DetectLang` puntúa palabras frecuentes, tildes y ¿¡ñ de la pregunta; los textos fijos
  y los datos de la app (descripciones, mensajes del dev) van en ese idioma, con el del despliegue
  como respaldo. La instrucción 6 pide responder en el idioma de la pregunta y nombrar las etiquetas
  tal como se ven aunque estén en otro idioma.
- HU-AGE-07: contadores en SQLite de la réplica (`agent_usage` por sesión, `agent_daily` por día UTC),
  dentro de una transacción antes de llamar al agente. Al alcanzar el límite responde el texto fijo
  `agent.limit.session` o `agent.limit.day`; al pasar el 80 % del límite diario deja un aviso en el log.
- HU-AGE-09: historial en memoria por sesión, últimos 6 turnos y hasta 1000 sesiones. Va como
  `<history>` (JSON, datos) en el mensaje del usuario; la regla 7 lo declara solo contexto. Al cerrar
  o reiniciar la sesión la réplica llama `Forget`.
- HU-OBS-01: cada llamada del agente se guarda en la tabla `llm_usage` de la misma base SQLite con
  etapa, sesión, proveedor, modelo, tokens y costo (precios en `llm.prices` de `replica.yml`).
  `bunji-replica cost --config replica.yml [--json]` informa total, por etapa, por sesión y por día.

Cambio de formato: `BlockedRoute` gana `title`; dos pruebas U de H7 (`TestREV01_2_…` y
`TestREV_ReviewStagePublishes`) comparaban el formato anterior y se actualizaron a esperar el título.
No cambia ningún criterio.

No verificado: todas las A de estas historias (BL-005) y T-AGE-06.1 (E, BL-003). Que el LLM real use
el historial o responda en el idioma pedido no está probado. La detección de idioma es heurística
para español e inglés; con otros idiomas usa el del despliegue.

## Verificación y corrección de la guía (HU-AGE-02)

Hecho: el agente guarda por sesión la guía activa (destino, pasos, paso actual e idioma). El widget
informa a `POST /__bunji/api/state` la ruta de la página y el paso que muestra al cargar cada página
con una guía, al terminar el último paso y al cerrarla. La réplica pone la sesión y el rol del enlace;
nunca usa los que mande el cliente.

- Si la página es la del paso actual o la de uno posterior, la guía sigue desde ahí (CA-AGE-02.1).
- Si es otra pantalla del modelo, recalcula con `ShortestPath` desde su estado actual hasta el mismo
  destino y avisa con `agent.guide.recomputed` (CA-AGE-02.2). Sin ruta, la guía termina con
  `agent.guide.no_route`. Una página fuera del modelo (por ejemplo una integración simulada) deja la
  guía en espera.
- Al cerrar la guía queda marcada como abandonada; la siguiente respuesta de esa sesión agrega
  `agent.guide.resume` y el widget muestra el botón «Retomar la guía», que continúa desde la página
  actual (CA-AGE-02.3).
- Una respuesta sin pasos ya no borra la guía en pantalla; una guía nueva reemplaza a la anterior.

Decisión: el estado se reconoce por la pantalla (ruta), no por la huella del árbol. El plan admite
calcular la huella en el navegador o en el servidor; reconocer por pantalla evita repetir el algoritmo
de huellas en TypeScript, pero no distingue dos estados de una misma pantalla (por ejemplo el
formulario vacío y con error). Por eso el paso siguiente se reconoce cuando cambia la pantalla.

No verificado: las A (BL-005). El widget se probó solo con `tsc --strict` y el empaquetado de esbuild.
