# Fase 0: prototipo P1 (primera tarea de Claude Code)

Antes de escribir código del producto se valida el riesgo principal (N1): levantar repos reales con la cascada de ejecución (ADR-007). Si P1 no cumple su criterio de éxito, **no se empieza el producto**: se reporta y se decide en el chat.

**Avance en paralelo (D-08):** con P1 en curso y sin fallos, se puede avanzar de H1 a H4. H5 no empieza hasta que P1 cumpla su criterio de éxito. Si P1 falla, se detiene todo el producto y se reporta. Mientras faltan proyectos del dev, la cascada se puede probar con repos públicos de stacks equivalentes; esos resultados son provisionales y no cuentan para el criterio de éxito.

- **Proyectos:** cuatro. Los tres del dev (React + Spring, Laravel y uno incompleto) y el repositorio público `Rodrigo-Ux2/Ontologia_peliculas_terror` (Express + TypeScript con Apache Jena Fuseki y consultas SPARQL; frontend React en desarrollo), fijado en el commit `06b8acd`. Los proyectos no se copian a este repositorio: se referencian por URL o ruta local y commit.
- **Alcance:** una CLI mínima desechable que materializa el proyecto local, detecta el stack, recorre la cascada (compose o devcontainer, Railpack por CLI, agente de reparación con el LLM real del dev, flujo asistido), genera la receta, levanta el sistema y verifica su salud.
- **Fuera de alcance:** exploración, simuladores, modelo del sistema y servidor de réplica.
- **"Levantado" significa:** la verificación de salud responde sin error 5xx. En el proyecto incompleto puede haber pantallas con errores; eso no cuenta como fallo de P1.
- **Criterio de éxito:** 4 de 4 proyectos levantados, con receta reproducible (una segunda ejecución levanta sin LLM y sin preguntas) y como máximo 3 preguntas del flujo asistido por proyecto.
- **Entregables:** por proyecto, el método que funcionó, las iteraciones del agente, las preguntas hechas al dev, los tokens consumidos, el tiempo total y los errores encontrados; las recetas generadas; y la lista de hallazgos que afectan historias o decisiones, para el registro de problemas.
- **Tiempo:** sin límite; tarda lo que tenga que tardar.
- **Código:** en este mismo repositorio, en la carpeta `spikes/p1/`, como módulo Go propio (su propio `go.mod`), de modo que `go build ./...`, `go test ./...` y `golangci-lint run ./...` desde la raíz no lo incluyen y sus dependencias no entran al `go.mod` del producto. Usa solo piezas del stack tecnológico. Es desechable: nada pasa al producto sin entrar por una historia de este documento. No lo importa ningún paquete del producto, está fuera de golangci-lint y de las reglas de dependencia, y se borra al cerrar H0 dejando sus resultados en la bitácora.
