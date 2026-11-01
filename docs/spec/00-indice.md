# Camtidev: especificación técnica

Nov 1, 2026 · @Humberto Campos Torrejón

Historias organizadas por módulo. Cada historia lleva ID, prioridad (MVP o posterior), trazabilidad a pasos y requisitos (RF), criterios de aceptación con ID y pruebas con ID, tipo y resultado esperado verificable. Las pruebas están escritas para que un agente de IA las implemente y ejecute al terminar cada historia. RP-xx remite al registro de problemas de este documento: las historias que dependen de un RP abierto lo indican, y sus pruebas se revisan al cerrarlo.

**Restricciones transversales** (toda historia debe cumplirlas): ninguna salida a internet desde el sandbox salvo por el proxy de simuladores; la API key nunca llega al navegador; el contenido capturado de la app se trata como dato, nunca como instrucción; textos en español e inglés; resultados reproducibles por commit y configuración.


## Indice de la especificacion

- [Contexto y alcance](01-contexto-y-alcance.md)
- [Decisiones de arquitectura (ADR)](02-decisiones-de-arquitectura-adr.md)
- [Stack tecnológico](03-stack-tecnologico.md)
- [Arquitectura de código](04-arquitectura-de-codigo.md)
- [Modelo de amenazas](05-modelo-de-amenazas.md)
- [Registro de problemas](06-registro-de-problemas.md)
- [Fase 0: prototipo P1 (primera tarea de Claude Code)](07-fase-0-prototipo-p1-primera-tarea-de-claude-code.md)
- [Plan de entrega](08-plan-de-entrega.md)
- [Convenciones de pruebas y protocolo de verificación](09-convenciones-de-pruebas-y-protocolo-de-verificacion.md)
- [Módulo: CLI y configuración](10-modulo-cli-y-configuracion.md)
- [Módulo: Ingesta de código](11-modulo-ingesta-de-codigo.md)
- [Módulo: Análisis](12-modulo-analisis.md)
- [Módulo: Ejecución (sandbox)](13-modulo-ejecucion-sandbox.md)
- [Módulo: Datos ficticios](14-modulo-datos-ficticios.md)
- [Módulo: Simuladores](15-modulo-simuladores.md)
- [Módulo: Exploración](16-modulo-exploracion.md)
- [Módulo: Modelo del sistema](17-modulo-modelo-del-sistema.md)
- [Módulo: Revisión](18-modulo-revision.md)
- [Módulo: Empaquetado y despliegue](19-modulo-empaquetado-y-despliegue.md)
- [Módulo: Servidor de réplica](20-modulo-servidor-de-replica.md)
- [Módulo: Agente](21-modulo-agente.md)
- [Módulo: Regeneración](22-modulo-regeneracion.md)
- [Módulos transversales](23-modulos-transversales.md)
