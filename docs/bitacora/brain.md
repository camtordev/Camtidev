> **Histórico.** Este formato se sustituyó por `bto/2` el 2026-12-31 (D-27) y `internal/brain` se borró. Ver `bto2.md`.

# Módulo `brain` — cerebro del sistema en `.bto`

Fecha: 2026-12-23. No es una historia de la especificación: es un objetivo de `docs/vision.md` (formato portable del
mapa del sistema) que el dueño pidió adelantar. No cambia ningún criterio de aceptación ni ADR.

## Qué hace

`bunji generate` añade una etapa `brain` después de `review`. Lee el modelo publicado (`review/published`), el informe
de exploración y la identidad del análisis, construye un grafo tipado y lo empaqueta en `brain/brain.bto`. `generate`
imprime la ruta («Cerebro: …») y la reporta en `--json` (`brain`). El formato está en `docs/cerebros/formato-bto.md`.

## Paquetes y archivos

- `internal/brain/` (nuevo): `doc.go`, `brain.go` (tipos y constantes), `build.go` (pantallas, guardas, referencias al
  código), `fields.go` (campos, reglas y mensajes), `navigation.go` (navegación, acceso por rol, texto no confiable),
  `canonical.go` (JSON canónico y orden), `container.go` (escritura del `.bto`), `reader.go` (lectura con
  verificación, búsqueda y camino más corto), `words.go` (palabras del índice sin acentos).
- `internal/cli/brainstage.go` (nuevo): la etapa; `generator.go`, `generate.go`, `generate_target.go`, `keys.go`:
  cableado y salida. `i18n/{es,en}.yaml`: `cli.generate.brain`. `schemas/generate.schema.json`: propiedad `brain`.
- `docs/cerebros/herramientas/bto.py`: el lector de referencia en Python lee la salida de Go (relación `access`).

## API exportada

- `brain.Build(Input) Graph`: el grafo del modelo publicado. Une `/x/:id` y `/x/{id}` en un nodo; agrupa las
  transiciones entre dos pantallas en una arista con hasta 6 etiquetas y sus dos mejores localizadores; añade el acceso
  por rol y el estado de cada ruta de la exploración; marca el texto de la app dirigido a una IA.
- `brain.Encode(Graph) ([]byte, error)`: el `.bto`; el mismo grafo da los mismos bytes.
- `brain.Decode([]byte) (*File, error)`: verifica magic, hash del archivo y hash de cada sección (`ErrCorrupt`).
- `(*File).Search(text)`, `(*File).Path(from, to, role)`: búsqueda por palabra (también por el texto de los enlaces,
  en la pantalla donde están) y camino más corto respetando el rol.
- `brain.ScreenID`, `brain.NormalizeRoute`, `brain.Words`, `Kinds`, `Rels` (el orden de estas dos listas es formato).

## Pruebas

| Prueba | Qué comprueba | Resultado |
| --- | --- | --- |
| `TestBrain_RouteVariantsShareOneScreen` | `:id` y `{id}` en un nodo, con alias | pasa |
| `TestBrain_FieldsCarryRulesAndMessages` | reglas y mensajes reales por campo | pasa |
| `TestBrain_NavigationGroupsLabelsWithLocators` | una arista por destino, localizadores en orden | pasa |
| `TestBrain_AccessAndUnreachableRoutes` | permisos por rol; rutas inalcanzables marcadas | pasa |
| `TestBrain_GuardsSourcesAndUntrustedText` | guardas, `archivo:línea`, texto no confiable | pasa |
| `TestBrain_NoCredentialReferences` | sin referencias a credenciales | pasa |
| `TestBrain_EncodeDecodeRoundTrip` | ida y vuelta exacta, commit en META | pasa |
| `TestBrain_SameGraphSameBytes` | reproducible | pasa |
| `TestBrain_DecodeRejectsDamagedFiles` | byte alterado, truncado, magic, vacío | pasa |
| `TestBrain_SearchIgnoresAccentsAndCase` | búsqueda; encontró que el índice no veía el texto de los enlaces (corregido) | pasa |
| `TestBrain_PathFollowsTheRole` | camino por rol | pasa |
| `TestBrainStagePacksThePublishedModel` (cli) | etapa real sobre F-LAR: pantalla oculta fuera, nombre sin credenciales de la URL | pasa |
| `TestBrainProjectName` (cli) | nombre del proyecto | pasa |

Además, seis corridas reales de `bunji generate` escribieron su cerebro (`docs/cerebros/corridas/`), y el lector y el
servidor MCP de Python los leen. Ninguno contiene contraseñas, secretos ni rutas locales (comprobado decodificándolos).

## Decisiones dentro del margen

- La etapa lee solo artefactos guardados (`Standalone`): una corrida que solo rehace el cerebro no levanta el sistema.
- El cerebro sale del modelo **publicado**: lo que el dev ocultó no llega al cerebro.
- El nombre del proyecto es el último segmento del repositorio, nunca la URL ni la ruta local.

## Problemas encontrados

- `project.languages` queda vacío porque la colección `components` del modelo está vacía en todas las corridas.
- El cerebro hereda los huecos del modelo publicado. BL-007 (recursos de CDN) quedó resuelto por D-17: los hosts externos
  van en el atributo `external_unavailable` de cada pantalla.

## Página HTML (`--html`, 2026-12-23)

`bunji generate --html` escribe también `brain/brain.html`: una página autocontenida con búsqueda (también por los
mensajes de error), la ficha de cada pantalla (campos, reglas, mensajes reales, guardas, acceso por rol, recursos de
Internet no disponibles, texto no confiable) y una guía entre pantallas por rol, con los localizadores de cada paso.
Los textos de la interfaz siguen `language` de `config.yml` (es/en; otro idioma cae a inglés).

- **Archivos:** `internal/brain/view.go` (modelo de vista), `texts.go` (textos es/en), `html.go` (`brain.HTML`),
  `page.html` (la página, embebida); `internal/cli` (opción `--html`, salida `brain_html` en `--json`),
  `i18n/{es,en}.yaml`, `schemas/generate.schema.json`.
- **Seguridad:** la página no carga nada de la red y su CSP lo prohíbe (`default-src 'none'`). Todo texto de la app va
  como JSON con `<`, `>` y `&` escapados y se escribe con `textContent`; el título se escapa con `html.EscapeString`.
- **Caché:** la página es salida de la etapa solo si se pide, así que activar o quitar `--html` repite la etapa.

| Prueba | Qué comprueba | Resultado |
| --- | --- | --- |
| `TestBrainHTML_CarriesEveryScreenWithItsSheet` | guardas, acceso, externos, reglas, mensajes y enlaces en la página | pasa |
| `TestBrainHTML_ApplicationTextNeverBecomesMarkup` | título, etiqueta y texto hostiles no generan marcado | pasa |
| `TestBrainHTML_SelfContained` | sin recursos externos; CSP presente | pasa |
| `TestBrainHTML_SameGraphSameBytesAndLanguages` | reproducible; es, en y caída a inglés | pasa |
| `TestBrainStageWritesThePageWhenAsked` (cli) | la etapa escribe la página solo con `--html` | pasa |
| Chromium (Playwright), seis cerebros | búsqueda, ficha y guía; 0 errores de consola; texto hostil mostrado como texto, 0 diálogos | pasa |
| `bunji generate --html` real sobre F-DEMO | imprime la ruta, `--json` la reporta; sin la opción, la página desaparece | pasa |

Las páginas de las seis corridas están junto a sus cerebros en `docs/cerebros/corridas/`.

**Permisos de Laravel (`internal/brain/guards.go`):** el cerebro reconoce, dentro de la lista completa de middleware de una
ruta, los que protegen (`Authenticate`, `auth:*`, `role:*`, `can:*`). Antes ninguna pantalla de pingcrm salía protegida.

**Rutas que solo conoce el código:** el cerebro las incluye con `explored: false`, con sus permisos, campos y reglas. En un sistema
sin páginas (una API) entran todos los métodos. Lo que el dev oculta en `review.yml` o excluye en `exclude_paths` no aparece, por
ruta y con cualquier método. La réplica sigue sin mostrarlas.

**Permisos por método (2026-12-24):** una página y lo que se envía a su dirección son un solo nodo. Si solo el envío pide sesión, la guarda
lleva su método (`auth (POST)`); antes la página pública parecía protegida.
