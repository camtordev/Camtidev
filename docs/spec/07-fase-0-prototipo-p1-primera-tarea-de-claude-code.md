# Fase 0: prototipo P1 (primera tarea de Claude Code)

Antes de escribir código del producto se valida el riesgo principal (N1): levantar repos reales con la cascada de ejecución (ADR-007). Si P1 no cumple su criterio de éxito, **no se empieza el producto**: se reporta y se decide en el chat.

- **Proyectos:** los tres del dev: React + Spring, Laravel y uno incompleto.
- **Alcance:** una CLI mínima desechable que materializa el proyecto local, detecta el stack, recorre la cascada (compose o devcontainer, Railpack por CLI, agente de reparación con el LLM real del dev, flujo asistido), genera la receta, levanta el sistema y verifica su salud.
- **Fuera de alcance:** exploración, simuladores, modelo del sistema y servidor de réplica.
- **"Levantado" significa:** la verificación de salud responde sin error 5xx. En el proyecto incompleto puede haber pantallas con errores; eso no cuenta como fallo de P1.
- **Criterio de éxito:** 3 de 3 proyectos levantados, con receta reproducible (una segunda ejecución levanta sin LLM y sin preguntas) y como máximo 3 preguntas del flujo asistido por proyecto.
- **Entregables:** por proyecto, el método que funcionó, las iteraciones del agente, las preguntas hechas al dev, los tokens consumidos, el tiempo total y los errores encontrados; las recetas generadas; y la lista de hallazgos que afectan historias o decisiones, para el registro de problemas.
- **Tiempo:** sin límite; tarda lo que tenga que tardar.
- **Código:** repositorio separado `camtidev-spikes`. Es desechable: nada pasa al producto sin entrar por una historia de este documento.
