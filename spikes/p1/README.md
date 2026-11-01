# P1 — prototipo de la Fase 0 (desechable)

Valida el riesgo N1: levantar repos reales con la cascada de ejecución (ADR-007). Ver
`docs/spec/08-fase-0-prototipo-p1-primera-tarea-de-claude-code.md`.

Es un módulo Go aparte: `go build ./...` y `golangci-lint` desde la raíz del producto no lo incluyen.
Nada de aquí pasa al producto sin entrar por una historia, y la carpeta se borra al cerrar H0.

## Uso

```bash
go build -o p1 .
./p1 run --url https://github.com/Rodrigo-Ux2/Ontologia_peliculas_terror \
  --ref 06b8acdcf528754b995631bdd348344911c53243 --name peliculas --answers answers/peliculas.yml
```

- `--path` en lugar de `--url` para un repo local; sin `--ref` toma el estado actual (no reproducible).
- `--interactive` pregunta en la terminal lo que falte; sin él, una pregunta pendiente termina con error.
- La key del LLM se lee solo de la variable que nombra `config.yml` (`CAMTIDEV_LLM_KEY`).
- Requiere Docker con Compose y Buildx, y Railpack `0.43.0` en el `PATH`.

## Cascada

1. Receta guardada y válida (mismo hash de lockfiles): se reconstruyen los componentes con Railpack y se
   levanta sin LLM ni preguntas.
2. `docker-compose.yml` o `compose.yml` del proyecto.
3. Railpack: `railpack prepare` y `docker buildx build` con el frontend de Railpack.
4. Agente de reparación con el LLM del dev (solo cambia la receta). *Pendiente.*
5. Flujo asistido: preguntas concretas, con el motivo.

Cada ejecución deja en el espacio de trabajo `recipe.yml`, `report.json`, los logs de construcción y
`containers.log`.

## Ajuste para hosts con proxy que inspecciona TLS

`host_build_env` en `config.yml` es solo para entornos como la sesión en la nube donde corre P1: inyecta
un certificado y `HTTPS_PROXY` en los pasos de construcción y de carga de datos. No es comportamiento del
producto; en la máquina del dev queda vacío.

## Respuestas

`answers/<proyecto>.yml` guarda las respuestas del flujo asistido. Una respuesta propuesta por el agente
solo vale para P1 cuando el dev la aprueba.
