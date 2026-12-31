# Bitácora: cerebro bto/2

## 2026-12-30 — Primera versión en Go

**Hecho.** Seis paquetes y un programa, solo con la biblioteca estándar:

| Paquete | Qué hace |
| --- | --- |
| `internal/bto` | Escribe, lee y valida `bto/2` |
| `internal/codemap` | Lee el código sin ejecutarlo |
| `internal/live` | Recorre la aplicación encendida, con las escrituras bloqueadas |
| `internal/brainmap` | Une las dos fuentes, marca conflictos y calcula las tareas |
| `internal/assist` | Pide textos al LLM según el nivel |
| `internal/guide` | Hace la guía HTML desde el `.bto` |
| `cmd/bunji-brain` | El programa de una sola ejecución |

**Pruebas.** `go vet` y `go test` de los seis paquetes y de `internal/archtest`: en verde. Medición en `docs/bto2/MEDICION.md`.

**Sin comprobar.** El resto del repositorio: esta máquina no pudo descargar las dependencias de Go, así que no se compiló ni se
probó. No se modificó ningún archivo `.go` anterior. `golangci-lint` tampoco se ejecutó.

**Pendiente.**

- 23 funciones pasan el límite de complejidad de 15, y 65 líneas el de 120 caracteres (casi todas, expresiones regulares).
  `golangci-lint` va a fallar hasta dividirlas.
- `bunji generate` sigue escribiendo el formato viejo, y `internal/agent` lee el modelo interno. Falta que usen `bto/2`.
- `bunji-brain` no levanta la aplicación. Falta unirlo con `internal/execution/cascade`.

## 2026-12-30 — Estructura de la BD y huecos para la IA

- `internal/codemap/database.go`: longitud, unicidad y valores permitidos desde SQL, migraciones de Laravel, `schema.rb`, SQLAlchemy,
  JPA y Prisma.
- `internal/codemap/gaps.go` e `internal/assist/gaps.go`: Bunji detecta el hueco, envía hasta 2600 bytes y comprueba la respuesta.
- `--llm-files` permite que otro agente haga de API.
- Pendiente: conectarse a una BD real con solo lectura, y leer catálogos de roles con permiso.

## 2026-12-30 — Medición con la aplicación encendida

- Cuatro proyectos encendidos; resultados en `docs/bto2/MEDICION.md`.
- `internal/live` ya no toma por pantalla un archivo que no es HTML, y distingue rechazo de redirección.

## 2026-12-30 — Prueba ciega con 5 proyectos nuevos

Resultado y correcciones en `docs/bto2/MEDICION.md`. Nuevo `internal/codemap/blade.go`.
