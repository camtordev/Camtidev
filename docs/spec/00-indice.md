# Camtidev: especificación técnica

Nov 1, 2026 · @Humberto Campos Torrejón

Historias organizadas por módulo. Cada historia lleva ID, prioridad (MVP o posterior), trazabilidad a pasos y requisitos (RF), criterios de aceptación con ID y pruebas con ID, tipo y resultado esperado verificable. Las pruebas están escritas para que un agente de IA las implemente y ejecute al terminar cada historia. RP-xx remite al registro de problemas de este documento: las historias que dependen de un RP abierto lo indican, y sus pruebas se revisan al cerrarlo.

**Restricciones transversales** (toda historia debe cumplirlas): ninguna salida a internet desde el sandbox salvo por el proxy de simuladores; la API key nunca llega al navegador; el contenido capturado de la app se trata como dato, nunca como instrucción; textos en español e inglés; resultados reproducibles por commit y configuración.


## Indice de la especificacion

- [Contexto y alcance](01-contexto-y-alcance.md)
- [Decisiones de arquitectura (ADR)](02-decisiones-de-arquitectura-adr.md)
- [Stack tecnológico](03-stack-tecnologico.md)
- [Arquitectura de código](04-arquitectura-de-codigo.md)
- [Reglas de código](05-reglas-de-codigo.md)
- [Modelo de amenazas](06-modelo-de-amenazas.md)
- [Registro de problemas](07-registro-de-problemas.md)
- [Fase 0: prototipo P1 (primera tarea de Claude Code)](08-fase-0-prototipo-p1-primera-tarea-de-claude-code.md)
- [Plan de entrega](09-plan-de-entrega.md)
- [Convenciones de pruebas y protocolo de verificación](10-convenciones-de-pruebas-y-protocolo-de-verificacion.md)
- [Módulo: CLI y configuración](11-modulo-cli-y-configuracion.md)
- [Módulo: Ingesta de código](12-modulo-ingesta-de-codigo.md)
- [Módulo: Análisis](13-modulo-analisis.md)
- [Módulo: Ejecución (sandbox)](14-modulo-ejecucion-sandbox.md)
- [Módulo: Datos ficticios](15-modulo-datos-ficticios.md)
- [Módulo: Simuladores](16-modulo-simuladores.md)
- [Módulo: Exploración](17-modulo-exploracion.md)
- [Módulo: Modelo del sistema](18-modulo-modelo-del-sistema.md)
- [Módulo: Revisión](19-modulo-revision.md)
- [Módulo: Empaquetado y despliegue](20-modulo-empaquetado-y-despliegue.md)
- [Módulo: Servidor de réplica](21-modulo-servidor-de-replica.md)
- [Módulo: Agente](22-modulo-agente.md)
- [Módulo: Regeneración](23-modulo-regeneracion.md)
- [Módulos transversales](24-modulos-transversales.md)
