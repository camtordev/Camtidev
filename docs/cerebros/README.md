> **Histórico.** El formato actual es `bto/2`: `docs/bto2/ESPECIFICACION.md`. Los inventarios de `herramientas/` siguen en uso.

# Cerebros de sistemas analizados

> `bunji generate --html` escribe además `brain/brain.html`, una página autocontenida del cerebro (búsqueda, ficha de
> cada pantalla y guía por rol). Las de `corridas/*.html` se abren con cualquier navegador.

> Desde el 2026-12-23 `bunji generate` escribe el cerebro solo (`<workspace>/brain/brain.bto`). Los de `corridas/` salen
> de corridas reales con cinco proyectos de código abierto y F-DEMO; ver `docs/bitacora/corrida-proyectos-reales.md`.

Un «cerebro» es el modelo de un sistema analizado por Bunji, reunido por sistema en pocos archivos. Se generó el 2026-12-22 desde
`review/published` de tres corridas (ver `docs/bitacora/corrida-proyectos-reales.md`). El LLM de esas corridas fue Claude respondiendo
a mano: sirven para probar el formato, no como medida de calidad.

Por cada sistema (`f-demo`, `microblog`, `realworld`):

| Archivo | Para qué sirve |
| --- | --- |
| `<s>.md` | Lectura humana o contexto para pegar a un LLM: pantallas, campos con reglas y acciones agrupadas por destino. |
| `<s>.json` | Cerebro jerárquico (`bunji-brain/1`): sistema, roles, pantallas con sus campos, reglas, acciones y elementos. |
| `<s>.graph.json` | Grafo tipado (`bunji-graph/1`): nodos `system`, `role`, `screen`, `field`, `rule`, `guard`; aristas `has_screen`, `has_field`, `validated_by`, `protected_by`, `navigates_to`, `can_reach`. |
| `<s>.mmd` | Mapa de navegación en Mermaid (se dibuja en GitHub y en la mayoría de editores). |
| `<s>.bto` | El mismo grafo, su índice de búsqueda y metadatos en un contenedor binario reproducible y verificable. Ver `formato-bto.md`. |
| `herramientas/bto_mcp.py` | Servidor MCP: un chatbot consulta el `.bto` como herramienta (explicar pantalla, reglas de un campo, guía paso a paso). |
| `herramientas/bto-guide.js` | Resalta en la página real el paso de la guía que corresponde a la pantalla actual. |
| `<s>.sqlite` | El mismo grafo en SQLite con búsqueda de texto (FTS5) para consultas y caminos. |

Las pantallas `/x/:id` (del código) y `/x/{id}` (explorada) se unen en un solo nodo.

## Consultas

```bash
python3 docs/cerebros/herramientas/query.py docs/cerebros/f-demo.sqlite search correo email
python3 docs/cerebros/herramientas/query.py docs/cerebros/f-demo.sqlite path /admin/usuarios '/clientes/{id}/editar'
python3 docs/cerebros/herramientas/query.py docs/cerebros/f-demo.sqlite rules email
python3 docs/cerebros/herramientas/query.py docs/cerebros/f-demo.sqlite around /panel
```

## Regenerar

```bash
python3 docs/cerebros/herramientas/brain.py <workspace> "<nombre>" docs/cerebros/<s>
python3 docs/cerebros/herramientas/graph.py docs/cerebros/<s>.json docs/cerebros/<s>
```

`<workspace>` es la carpeta `~/.cache/bunji/<clave>` de una corrida de `bunji generate`.

## Límites

- Son scripts de ayuda en Python, no parte del producto. Un `bunji export` en Go que emita este formato es el paso natural; entra en
  el formato portable de `docs/vision.md`, fuera del MVP.
- Solo reflejan lo publicado (`review/published`). No incluyen las evidencias, que siguen en `facts.json` y `evidence.json` de la corrida.
- Lo que el análisis no vio no está: `flows`, `integrations` y `components` salieron vacíos. En `microblog` y `realworld` casi todas las
  pantallas son «conocidas por el código» y sin explorar, porque no hubo usuarios de prueba.
