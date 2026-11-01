# Reglas de código

Aprobadas en D-07. Se aplican a todo el código del producto y se verifican en CI.

### Herramienta

golangci-lint v2.15.0, fijado en CI. La configuración está en `.golangci.yml`. Ningún límite se sube ni se desactiva con `//nolint`; si parece necesario, es un bloqueo.

### Límites

| Límite | Valor | Verificación |
| --- | --- | --- |
| Líneas por archivo | 500, contando todas, incluidos comentarios y líneas en blanco | revive `file-length-limit` |
| Líneas por función | 60, incluidos comentarios | funlen |
| Sentencias por función | 40 | funlen |
| Complejidad ciclomática | 15 | cyclop |
| Complejidad cognitiva | 20 | gocognit |
| Anidamiento de control | 4 niveles | revive `max-control-nesting` |
| Caracteres por línea | 120, con tabulación = 4 | lll |

- Los límites aplican también a los archivos `_test.go`.
- **Excepciones:** código generado (con la cabecera `// Code generated … DO NOT EDIT.`), `schemas/`, `testdata/` y `spikes/`.
- Una prueba U en `internal/archtest` cuenta las líneas de los archivos `.ts`, `.tsx` y `.yaml` con el mismo límite de 500. Ese paquete también aloja la verificación de las reglas de dependencia.
- Si un archivo pasa del límite, se divide por responsabilidad. Nunca se crean archivos tipo `parte2.go`.

### Organización de cada paquete

- `doc.go` con el comentario del paquete.
- `<módulo>.go` con las interfaces públicas y `New(...)`.
- Un archivo por responsabilidad, con su `_test.go` al lado y su `testdata/`.
- Subpaquetes para partes independientes: `analysis/{stack,introspect,openapi,treesitter,llmextract}`, `execution/{cascade,recipe,sandbox}` y `simulators/{proxy,dns,catalog}`.
- Dobles de prueba en paquetes `<x>test`, por ejemplo `llmtest`.
- Prohibidos los paquetes `util`, `common` y `helpers`.

### Reglas de Go

- Errores envueltos con `%w` y errores centinela por paquete; nunca `panic` en la lógica normal.
- `context.Context` como primer parámetro en toda operación de E/S.
- Sin estado global ni `init()`; las dependencias llegan por constructor (ADR-024).
- Interfaces pequeñas, definidas en el paquete que las usa.
- Todo lo exportado está documentado.
- Logs solo con el `*slog.Logger` inyectado.
- Pruebas basadas en tablas, con el ID de la especificación en el nombre.
- Formato con gofmt y goimports.

### Pruebas

| Prueba | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- |
| T-COD-01.1 | U | `golangci-lint run ./...` en CI | Sin incidencias |
| T-COD-01.2 | U | Un archivo `.ts` o `.yaml` de 501 líneas fuera de `testdata/` | `internal/archtest` falla |
| T-COD-01.3 | U | Un archivo generado de más de 500 líneas | Sin incidencias |
