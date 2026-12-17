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
