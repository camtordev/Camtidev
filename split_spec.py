#!/usr/bin/env python3
"""Divide la especificacion exportada de Camtidev en archivos por seccion.

Uso:
    python3 split_spec.py <especificacion.md> [carpeta_destino]

Por defecto escribe en docs/spec/. Cada titulo de nivel 2 ("## ...") genera un archivo
NN-titulo.md; el texto previo al primer titulo va a 00-indice.md junto con el indice.
Los titulos dentro de bloques de codigo se ignoran.
"""

import re
import sys
import unicodedata
from pathlib import Path


def slugify(text: str, max_len: int = 60) -> str:
    text = unicodedata.normalize("NFKD", text)
    text = "".join(c for c in text if not unicodedata.combining(c))
    text = re.sub(r"[^a-z0-9]+", "-", text.lower()).strip("-")
    return text[:max_len].rstrip("-") or "seccion"


def split(source: str):
    intro, sections = [], []
    current = None
    in_fence = False
    for line in source.splitlines():
        if line.lstrip().startswith("```"):
            in_fence = not in_fence
        if not in_fence and line.startswith("## "):
            current = {"title": line[3:].strip(), "lines": []}
            sections.append(current)
            continue
        (current["lines"] if current else intro).append(line)
    return intro, sections


def main() -> int:
    if len(sys.argv) < 2:
        print(__doc__)
        return 1
    source_path = Path(sys.argv[1])
    out_dir = Path(sys.argv[2]) if len(sys.argv) > 2 else Path("docs/spec")
    out_dir.mkdir(parents=True, exist_ok=True)

    intro, sections = split(source_path.read_text(encoding="utf-8"))
    if not sections:
        print("No se encontraron titulos de nivel 2 (## ...).", file=sys.stderr)
        return 2

    index_lines = [*intro, "", "## Indice de la especificacion", ""]
    for number, section in enumerate(sections, start=1):
        name = f"{number:02d}-{slugify(section['title'])}.md"
        body = "\n".join([f"# {section['title']}", *section["lines"]]).rstrip() + "\n"
        (out_dir / name).write_text(body, encoding="utf-8")
        index_lines.append(f"- [{section['title']}]({name})")
        print(f"escrito {out_dir / name}")

    (out_dir / "00-indice.md").write_text("\n".join(index_lines).rstrip() + "\n", encoding="utf-8")
    print(f"escrito {out_dir / '00-indice.md'} ({len(sections)} secciones)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
