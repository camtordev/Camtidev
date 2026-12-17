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
