# Plan desde el pivote a `bto/2` (2026-12-31)

Lo acordado por el dueño con otra IA y confirmado el 2026-12-31: el producto es el cerebro, no la réplica. Sustituye como guía de trabajo a
`plan-por-modulos.md`, que queda como historia de las mediciones.

## Flujo de `bunji generate`

1. **Leer el código** (`read/code.bto`). No instala ni ejecuta nada, y no necesita clave ni Docker.
2. **Visitar la aplicación** como visitante y con cada rol (`look/app.json`):
   - la que el dev tiene encendida, con `--app http://localhost:3000`. No usa Docker ni modelo;
   - o la que Bunji enciende en el sandbox.
   En su copia, además, envía los formularios para ver qué comprueban y qué dicen (`forms/observed.json`). Nunca en la del dev.
3. **Un solo cerebro** (`brain/brain.bto`), con cada dato marcado `both`, `code`, `app` o `conflict`.
4. La réplica navegable es una opción (`--replica`, D-28) y va después: si falla, el cerebro ya está.

## Estado

| Paso acordado | Estado |
| --- | --- |
| 1. Compilar y probar el repositorio entero | Hecho |
| 2. Dividir funciones largas; `golangci-lint` limpio | Hecho |
| 3. Encender la aplicación cuando no se da una dirección | Hecho: F-DEMO genera su cerebro sin que nadie la encienda, con 7 de 7 pantallas confirmadas y sus dos roles |
| 4. `bunji generate` escribe `bto/2`; borrar `internal/brain` | Hecho |
| 5. Que el asistente lea el `.bto` y no el modelo interno | Hecho en `internal/chat`: `bunji ask` y `bunji serve`. `internal/agent` queda para la réplica |
| 6. Más pruebas encendidas: Spring, Rails, Vue, Angular y un LLM real | Hecho con Spring, Rails, Vue, Next.js, Laravel, Django, Flask, Express y PHP (`bto2/MEDICION.md`). Faltan Angular y un LLM real |
| 6b. Subir los campos de Laravel y Next.js y las reglas en general | En curso: el modelo completa huecos (D-29) y sube las reglas del 45 al 54 % en cinco proyectos |
| 7. Otra prueba ciega, con proyectos nuevos | Pendiente |

## Reglas

Las de `CLAUDE.md` siguen. Además, del acuerdo:

1. Lo que no se entiende se deja fuera o va a `manifest.missing`. Nunca se adivina.
2. Todo dato lleva su origen y su estado.
3. El navegador no escribe, y solo abre lo que el código demuestra inofensivo.
4. La IA es opcional; lo que propone queda como `ai`, y solo si su línea lo prueba.
5. Se corrige por causa general. Antes de aceptar un cambio del lector se comparan los cerebros de los proyectos con inventario.
