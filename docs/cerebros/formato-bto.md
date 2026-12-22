# Formato `.bto` (borrador v1)

Contenedor binario de un cerebro de Bunji: el grafo del sistema, su índice de búsqueda y sus metadatos en **un archivo**, pensado
para abrirlo sin base de datos ni parsear todo. Es una propuesta; no es parte de la especificación ni de un ADR. El nombre es del dueño
del proyecto; aquí no se le asigna ningún significado. La implementación de referencia es `herramientas/bto.py` y cualquier otra debe
producir los mismos bytes para el mismo grafo.

## Qué resuelve y qué no

| Resuelve | No resuelve |
| --- | --- |
| Un solo archivo con grafo, índice y metadatos. | Reducir el tamaño de sistemas chicos: con F-DEMO (36 nodos) pesa 1945 B contra 1694 B del `graph.json` con gzip, porque el directorio y los hashes ocupan unos 290 B. |
| Leer una sección sin descomprimir las demás. | Sustituir al modelo publicado: no lleva evidencias, capturas ni la receta. Las referencia por clave de análisis. |
| Detectar archivos alterados o cortados (SHA-256 por sección y del archivo). | Firmar. La firma criptográfica de autor queda para el formato portable de `docs/vision.md`. |
| Reproducibilidad: el mismo grafo da los mismos bytes (sin fechas, todo ordenado). | |
| Búsqueda por palabra sin recorrer el grafo (índice invertido con deltas). | |
| Contexto compacto para un LLM: una pantalla con sus campos, reglas y destinos son ~400 B contra 4,3 KB del resumen entero y 22,5 KB del JSON. | |

## Estructura

Todo entero va en little endian; `varint` es LEB128 sin signo.

```
0   magic     "BTO" 0x01
4   u8        número de secciones (5)
5   directorio, una entrada por sección (52 B):
      tag[4]  offset u64  tamaño_comprimido u32  tamaño_crudo u32  sha256_crudo[32]
..  secciones comprimidas con zlib, en el orden del directorio
-32 sha256 de todos los bytes anteriores
```

| Tag | Contenido |
| --- | --- |
| `META` | JSON canónico: `format` (`bto/1`), `graph` (`bunji-graph/1`) y lo que el emisor añada (sistema, clave de análisis). |
| `STRS` | Tabla de cadenas únicas, UTF-8, ordenadas y separadas por `\0`. Todo texto del resto del archivo es un índice a esta tabla. |
| `NODE` | `n`, y por nodo: `kind`, `id` (índice de cadena), atributos (índice de la cadena con el JSON canónico). Nodos ordenados por `id`. |
| `EDGE` | `m`, el número de aristas de cada nodo (formato CSR, aristas agrupadas por origen) y por arista: `rel`, destino (índice de nodo), atributos (índice de cadena). |
| `INDX` | Índice invertido: por palabra, su cadena y los nodos que la contienen en deltas. Las palabras van sin acentos, en minúscula, de 3 o más caracteres. |

`kind`: `system, role, screen, field, rule, guard`. `rel`: `has_role, has_screen, has_field, validated_by, protected_by,
navigates_to, can_reach`. Los índices de ambas listas son parte del formato; añadir valores exige subir la versión.

## Reglas de lectura

1. Rechazar si el magic no es `BTO\x01` o si el SHA-256 final no coincide.
2. Descomprimir una sección solo cuando se necesite y comprobar su longitud cruda y su hash.
3. Una versión mayor del magic no se interpreta.

## Pruebas hechas (2026-12-22)

- Ida y vuelta exacta del grafo en los tres sistemas (`bto.py verify`).
- Mismos bytes al empaquetar dos veces (`cmp`).
- Un byte alterado se rechaza con `corrupt file`.
- Búsqueda, camino más corto y contexto de pantalla sobre F-DEMO.

No hay pruebas con grafos grandes: el beneficio del acceso por secciones y del índice solo se podrá medir con un sistema de cientos de
pantallas.

## Uso

```bash
python3 docs/cerebros/herramientas/bto.py pack f-demo.graph.json f-demo.bto
python3 docs/cerebros/herramientas/bto.py info f-demo.bto
python3 docs/cerebros/herramientas/bto.py search f-demo.bto correo email
python3 docs/cerebros/herramientas/bto.py path f-demo.bto /admin/usuarios '/clientes/:id/editar'
python3 docs/cerebros/herramientas/bto.py context f-demo.bto /clientes/nuevo
```
