# Correr P1 en la máquina del dev

En la sesión en la nube, pingcrm (Laravel) y petclinic (React + Spring) no se pueden construir por el
proxy de esa sesión (BL-001 y BL-002 en `docs/bitacora/bloqueos.md`). En tu máquina no hace falta ningún
ajuste: `host_build_env` queda vacío en `config.yml`.

## Requisitos

- Docker con Compose v2 y Buildx.
- Go 1.24 o superior.
- git.
- Railpack **0.43.0** en el `PATH` (`railpack --version` debe decir `0.43.0`). Descarga:
  https://github.com/railwayapp/railpack/releases/tag/v0.43.0
- No hace falta API key: el agente de reparación está desactivado en P1 por ahora.

## Pasos

Desde la raíz del repo `Camtidev`, en la rama `claude/beautiful-wozniak-5stryr`:

```bash
cd spikes/p1 && go build -o p1 .
```

pingcrm (Laravel + Vue):

```bash
./p1 run --url https://github.com/inertiajs/pingcrm --ref 59c77d038f47 --name pingcrm --answers answers/pingcrm.yml
```

petclinic (React + Spring):

```bash
./p1 run --url https://github.com/spring-petclinic/spring-petclinic-reactjs --ref 4a6c26d99f48 --name petclinic --answers answers/petclinic.yml
```

Repite cada comando una segunda vez **sin** `--answers`: así se comprueba que la receta es reproducible
(sin preguntas y sin LLM).

## Qué enviar

Cada corrida imprime un JSON y deja en el espacio de trabajo (por defecto `~/.cache/camtidev-p1/<clave>/`,
la ruta sale en el log `materialized`) estos archivos:

- `report.json` de la primera y de la segunda corrida;
- `recipe.yml`;
- si falla: `build-*.log` y `containers.log`.

Pásalos por el chat (o súbelos a la sesión). No contienen secretos.

## Si una corrida falla

Es un resultado válido de P1. Si la cascada hace una pregunta nueva, aparece en el error con su ID: agrega
la respuesta al archivo de `answers/` correspondiente y vuelve a correr. Cuéntame cuántas preguntas
hicieron falta en total por proyecto (el criterio es como máximo 3).
