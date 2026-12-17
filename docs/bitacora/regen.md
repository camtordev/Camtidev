# Bitácora: regeneración (H9)

Spec: `docs/spec/23-modulo-regeneracion.md`. Plan: parte I.

## HU-REG-01 · Reutilización total sin cambios, 2026-12-17

### Qué se hizo

- La reutilización por clave ya existía en el orquestador (etapas con manifiesto válido se saltan).
- `pipeline.Standalone`: una etapa que solo lee artefactos no revive las etapas reutilizadas antes que
  ella. La etapa `review` (que corre siempre, HU-REG-03) lo implementa, así una regeneración sin cambios
  no levanta el sistema. Con `--keep-running` sí lo levanta, porque el dev lo quiere servir.
- `Workspace.Forget` borra los manifiestos de todas las etapas; `bunji generate --force` lo usa antes de
  correr (CA-REG-01.2).

### Pruebas

- U: TestREG01_1_*, TestREG01_2_*, TestREG01_ForgetWithoutWorkspace (`internal/pipeline`),
  TestREG01_2_ForceFlag, TestREG01_SameKeyReusesForceRuns (`internal/cli`).
- Sin correr: T-REG-01.1 y 01.2 (A con F-LAR; BL-001, BL-005).

## HU-REG-02 · Regeneración incremental, 2026-12-17

### Qué se hizo

- Paquete `internal/regen`: índice `<cache>/bunji/index.json` (repo → commit y clave de cada análisis),
  `Changed` (git diff entre el commit anterior y el actual, o el árbol de trabajo con los no rastreados),
  `Affect` (archivos cambiados → pantallas por la evidencia de código de sus hechos, más las que dependen de
  ellas por transiciones) y `Merge` (copia del modelo anterior lo que no se exploró de nuevo, con sus IDs).
- Nueva etapa `regen` antes de `explore`: escribe `regen/plan.json` y copia el modelo anterior a
  `regen/previous`. Plan completo cuando: no hay análisis previo, `--force`, repositorio remoto, git falla,
  cambio global (dependencias, migraciones, `config/`, `bootstrap/`, `.bunji/`) o archivo sin evidencia.
  `.bunji/review.yml` se ignora (las decisiones se reaplican siempre).
- `explore` lee el plan: con plan parcial explora solo las rutas de las pantallas afectadas
  (`Input.Only`); `report.json` lleva `partial`.
- `model` mezcla el modelo nuevo con el anterior, copia la evidencia que falta y valida integridad y
  evidencia.
- `generate` registra cada análisis exitoso en el índice.

### Límites

- El análisis estático se repite completo (es barato); lo parcial es la exploración, que es lo costoso.
- La página de login se visita siempre para iniciar sesión.
- Repositorio remoto (URL): siempre completo (no hay árbol local para el diff).
- Con un análisis anterior sucio, el diff es contra su commit base: puede marcar de más, nunca de menos.

### Pruebas

- U: `internal/regen` (TestREG02_*), `internal/explore` TestREG02_2_*, `internal/cli` TestREG02_*.
- Sin correr: T-REG-02.2 a 02.4 (A con F-LAR; BL-001, BL-005).

## HU-REG-03 · Conservar decisiones de revisión, 2026-12-17

### Qué se hizo

- Sin código nuevo de producción: la etapa `review` corre siempre y reaplica `.bunji/review.yml` sobre el
  modelo del espacio de trabajo nuevo; las decisiones cuyo ID ya no existe quedan en `orphans` de
  `review/report.json` y como pendientes `orphan_decision` (HU-REV-03). Como los IDs son estables y
  `Merge` conserva los del modelo anterior, las decisiones siguen apuntando a las mismas pantallas.

### Pruebas

- U: TestREG03_1_*, TestREG03_2_* (`internal/cli`).
- Sin correr: T-REG-03.1 y 03.2 (A con F-LAR; BL-001, BL-005).

## HU-REG-04 · Reporte de cambios entre versiones, 2026-12-17

### Qué se hizo

- `regen.Diff`: `model.Compare` filtrado a pantallas, campos, validaciones (reglas) y flujos, con una
  etiqueta legible (ruta, pantalla · campo, campo · regla, objetivo del flujo).
- La etapa `regen` copia el modelo anterior siempre que exista (también con plan completo), para poder
  comparar.
- La etapa `review` escribe `review/changes.json` y agrega cada cambio a los pendientes
  (`model_change:<ID>`); `bunji review` también los lista y se aceptan con `--accept`.
- `bunji generate` imprime el resumen por colección (agregados, eliminados, modificados) y `--json` incluye
  `changes`.

### Desviación del plan

- El plan pone el archivo en `regen/changes.json`, pero la etapa `regen` corre antes de que exista el modelo
  nuevo; lo escribe la etapa `review` en `review/changes.json`.

### Pruebas

- U: `internal/regen` TestREG04_*, `internal/cli` TestREG04_*.
- Sin correr: T-REG-04.1 y 04.2 (A con F-LAR; BL-001, BL-005).

## Cierre de H9, 2026-12-17

- Diferidas T-MOD-05.2, T-REV-02.2 y T-REV-02.3: cubiertas en U (`internal/cli`
  TestMOD05_2_OtherScreensKeepTheirIDs, TestREV02_2_And_02_3_EditsAfterTheRegeneration) con una regeneración
  parcial del modelo de F-LAR. Las versiones I con F-LAR real siguen sin correr (BL-001, BL-005).
