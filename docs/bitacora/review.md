# Módulo `review` y comando `bunji review` (H7, HU-REV-01 a 05)

Paquete `internal/review` (solo importa `model`): lee y escribe `.bunji/review.yml`, lo valida con
`schemas/review.schema.json` (errores con línea y campo) y lo aplica al modelo de forma determinista. La etapa
`review` del pipeline va después de `model` y escribe `review/published/` (modelo publicado, `blocked.json` y la
evidencia que queda), `review/pending.json` y `review/report.json`. `bunji-replica serve --model` apunta a
`review/published/`.

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-REV-01.1 | U | pasa | `TestREV01_1_VisibilityReachesThePublishedModel` |
| T-REV-01.2 | I | no ejecutada (F-INC no se construye, BL-005) | U `TestREV01_2_ErrorScreenHiddenByDefault` |
| T-REV-01.3 | A | no ejecutada (BL-001, BL-005) | U `TestREV01_3_HiddenScreenIsPruned`; réplica `TestREV01_3_BlockedRouteIsNotShown` |
| T-REV-02.1 | U | pasa | `TestREV02_1_EditReplacesOneLanguage` |
| T-REV-02.2/02.3 | I | diferidas a H9 (D-04) | U `TestREV02_EditMarkedWhenElementChanged` |
| T-REV-03.1 | I | no ejecutada (BL-005) | U `TestREV03_1_PendingListsEveryKind`, `TestREV_ReviewStagePublishes` |
| T-REV-03.2 | I | no ejecutada (depende de `bunji package` y de F-LAR) | U `TestREV03_2_EverythingDecided` |
| T-REV-04.1 | A | no ejecutada (BL-001, BL-005; key) | réplica `TestREV04_1_MessageOnVisibleScreen`; agente `TestREV04_1_ActionMessageReachesTheAgent` |
| T-REV-05.1 | U | pasa | `TestREV05_1_ThreeDecisionsFile`, `TestREV05_ReviewCommandWritesOnlyWithWrite` |
| T-REV-05.2 | U | pasa | `TestREV05_2_ApplyIsDeterministic` |

## Decisiones

- **La etapa `review` corre siempre** (`pipeline.Refresher`): el dev edita `review.yml` fuera del pipeline. Las
  etapas siguientes se saltan si sus entradas no cambiaron.
- **`review.yml` no cambia la clave de análisis**: `ingest` lo excluye del hash de cambios sin commit, así editar
  decisiones no regenera todo (prepara HU-REG-02).
- **`accepted`** (lista de IDs de pendientes) es una extensión sobre el plan G.1: sin ella una discrepancia, una
  integración no disponible o una URL reemplazada no tienen forma de quedar "decididas" (CA-REV-03.2).
- **`message`** es un solo texto por pantalla o acción y se guarda en el idioma de `config.yml`
  (`dev_message[<idioma>]`).
- **Pantalla con error sin decisión → oculta** (CA-REV-01.2). `blocked.json` lista solo las pantallas GET ocultas
  por decisión o por error; las ocultas solo por la introspección no se bloquean en el proxy para no cortar
  llamadas de la app.
- **Poda**: al ocultar una pantalla salen sus estados, elementos, campos, reglas, acciones, transiciones,
  flujos que las usan, hechos, discrepancias y evidencia sin referencias. El publicado solo copia capturas y
  registros de red referenciados.
- **Esquema del modelo 1.1.0** (menor: campos opcionales `field.descriptions` y `action.dev_message`). La fixture
  F-LAR se actualizó a `1.1.0`.
- **Réplica**: una pantalla visible con mensaje del dev muestra un aviso `note` ("Nota del equipo"); una ruta de
  `blocked.json` responde 404 con "Esta pantalla no está disponible en la demostración.". El agente recibe el
  mensaje de la pantalla y el de la acción de cada elemento.
- **`bunji review [ruta]`** trabaja sobre la última corrida del caché (como `status`), lista pendientes (texto o
  `--json`) y escribe `.bunji/review.yml` solo con `--write`. Para publicar hay que volver a correr
  `bunji generate` (la etapa `review` se reaplica; el resto queda en caché).
- Al dejar de ser stub, `review` salió de la lista de comandos sin implementar de `TestNotImplementedCommands`
  y `TestRun/T-CLI-06.1` usa `init` (stub) para provocar el error conocido en inglés. La prueba y su criterio no
  cambian.

## Pendiente

- Pruebas I/A con F-INC y F-LAR (BL-001, BL-005).
- `bunji review` no comprueba que la última corrida sea del mismo repositorio que `[ruta]`.
