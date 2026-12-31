# Decisiones de arquitectura (ADR)

Decisiones cerradas. Cambiar cualquiera requiere un ADR nuevo que la reemplace, nunca una modificación silenciosa.

| ADR | Decisión | Motivo principal |
| --- | --- | --- |
| ADR-001 | Go como lenguaje del núcleo, la CLI y el servidor de réplica | El trabajo es orquestación y concurrencia; Railpack, chromedp y el ecosistema Docker están en Go |
| ADR-002 | Modelo open core: núcleo público; funciones empresariales en `ee/` con `//go:build ee`; servicio hospedado en repositorio privado | El núcleo nunca importa `ee/` ni conoce la multi-tenencia |
| ADR-003 | Licencia FSL-1.1-ALv2 para el núcleo, con CLA desde la primera contribución externa | Uso libre, incluso comercial, salvo competir; cada versión pasa a Apache 2.0 a los dos años. Se presenta como source-available, no como open source |
| ADR-004 | La réplica es el sistema real en contenedores con datos ficticios; WebAssembly queda fuera del MVP | Única vía a 95–100% de fidelidad para cualquier stack |
| ADR-005 | Orden del pipeline: ejecutar, luego identificar y explorar sobre el sistema corriendo | Las fuentes más fieles requieren el sistema en ejecución |
| ADR-006 | Navegador controlado por CDP con chromedp, no con Playwright | Playwright no tiene versión oficial para Go |
| ADR-007 | Construcción en cascada: compose o devcontainer, Railpack, agente de reparación, flujo asistido; el resultado es una receta | Los agentes solos tienen tasas de éxito bajas en repos arbitrarios |
| ADR-008 | Análisis estático con tree-sitter y adaptadores declarativos | Soporte multilenguaje extensible sin recompilar |
| ADR-009 | El agente responde con consultas estructuradas al modelo y resalta con Driver.js; toda afirmación con referencia | Evitar respuestas inventadas |
| ADR-010 | LLM detrás de una interfaz propia: adaptador compatible con OpenAI y adaptador Anthropic; la key la pone el dev | Proveedor intercambiable y costo a cargo del dev |
| ADR-011 | Revisión en el MVP: archivo de decisiones versionable más el comando `review`; interfaz web después (RP-01) | Menos trabajo inicial y decisiones auditables en git |
| ADR-012 | El cliente final entra con la sesión iniciada en un rol por defecto y puede cambiar de rol (RP-11) | Menor fricción para el cliente |
| ADR-013 | Tras la inactividad, la sesión se reinicia desde la plantilla con aviso (RP-10) | Más simple y barato que conservar bases clonadas |
| ADR-014 | Git se invoca con su CLI desde Go | Cubre submódulos y LFS sin depender de una librería parcial |
| ADR-015 | Nombre del proyecto: Bunji. Módulo Go github.com/camtordev/bunji | Sin conflictos encontrados; disponibilidad de organización y dominio por confirmar antes de publicar |
| ADR-016 | Un solo módulo Go: cmd/ con un ejecutable por programa, internal/ con un paquete por módulo, ee/ con build tags; adaptadores, simuladores y esquemas como carpetas de datos | Convención de Go; mínima complejidad para un solo desarrollador |
| ADR-017 | Archivos que edita el dev (configuración, receta, decisiones) en YAML validado con JSON Schema; artefactos internos en JSON canónico | Formato habitual para devs, admite comentarios |
| ADR-018 | Esos archivos viven en una carpeta propia en el repo del dev y solo se escriben por comando explícito (init, review, guardar receta); la generación nunca escribe en el repo; caché y artefactos fuera del repo | Versionables en git sin violar CA-ING-01.1 |
| ADR-019 | Widget del agente en TypeScript con Preact, compilado con esbuild desde Go y embebido en el binario del servidor de réplica | Componentes livianos; sin cadena de herramientas separada |
| ADR-020 | Respuestas del agente por Server-Sent Events; las preguntas por POST | Streaming de una vía con HTTP simple |
| ADR-021 | Los módulos corren en el mismo proceso, conectados por interfaces Go; las etapas se pasan artefactos en disco | Simple, depurable y fácil de probar con dobles |
| ADR-022 | Dos ejecutables: bunji (CLI) y bunji-replica (servidor); el servidor no importa análisis, ejecución ni exploración | Imagen del servidor más chica, sin cgo, y menor superficie de ataque |
| ADR-023 | Código, nombres de archivos y commits en inglés; documentación en inglés y español | Adopción y contribuciones fuera de la región |
| ADR-024 | Dependencias conectadas a mano por constructores que reciben interfaces; sin framework de inyección | Explícito y fácil de probar |
| ADR-025 | El servidor de réplica accede a Docker solo a través de wollomatic/socket-proxy, con lista blanca de llamadas y restricción de montajes | El socket directo equivale a root en el servidor del cliente |
| ADR-026 | Contenedores de la aplicación con runc endurecido (sin privilegios nuevos, capacidades mínimas, seccomp, límites, red sin salida); gVisor opcional si el servidor lo tiene | Equilibrio entre aislamiento y compatibilidad |
| ADR-027 | Acceso a la réplica con enlace con token revocable por cliente; autenticación básica opcional | Evita abuso de recursos y exposición del sistema del dev |
| ADR-028 | MySQL y MariaDB: un servidor compartido y una base por sesión restaurada desde un volcado lógico de la plantilla; un contenedor MySQL por sesión queda como respaldo si resulta lento | Lo más simple y barato para el MVP; tiempos a medir con los proyectos reales |
| ADR-029 | Construcción horizontal por hitos, módulo por módulo según dependencias; validación final con 3 proyectos del dev y 1 open source en Python o Node | Decisión del dev; orden predecible |
| ADR-030 | Integración continua en GitHub Actions con pruebas U, I y A en cada push; pruebas E fuera de CI | El repo vive en GitHub; las pruebas E tienen costo |
| ADR-031 | La especificación se exporta a docs/spec/ en Markdown, en español, un archivo por sección y módulo; CLAUDE.md (en español, corto) la referencia sin importarla; desde ese momento el repo es la fuente de verdad | Evitar sobrecargar el contexto; versionar la especificación con el código |
| ADR-032 | Ejecución continua de H0 a H10 con bitácora por módulo; los bloqueos se registran y se continúa con lo independiente | Decisión del dev; trazabilidad completa sin detener el avance |
| ADR-033 | El producto es el cerebro `.bto` (formato `bto/2`, `docs/bto2/`); la guía HTML, la API para un LLM y el video son usos que solo lo leen. Reemplaza el alcance de ADR-004 para el cerebro: no hace falta una réplica para generarlo | Decisión del dev del 2026-12-30. Confirmada por el dev el 2026-12-31 |
| ADR-034 | El código se lee sin instalarlo ni ejecutarlo (`internal/codemap`), con un lector por familia y solo la biblioteca estándar | De 128 proyectos a ciegas, 61 no arrancaron y se quedaron sin cerebro; leer no depende del arranque. Confirmada por el dev el 2026-12-31 |
| ADR-035 | Bunji puede conectarse a la aplicación que el dev ya tiene encendida (`internal/live`). Su navegador rechaza toda petición que no sea de lectura y solo abre las direcciones cuyo código demuestra que muestran una pantalla y no escriben; lo que no está demostrado no se visita y se anota. Solo una copia que puede cambiar (`--copy`) se recorre entera | Quita la causa principal de fallos sin tocar los datos del dev: muchos sistemas borran con un enlace normal, en cualquier idioma. Decisión del dev del 2026-12-30, confirmada el 2026-12-31 |
| ADR-036 | El LLM pone textos a datos que ya existen y, con permiso, propone reglas y permisos en los huecos que Bunji detecta; cada propuesta cita una línea que Bunji comprueba y queda marcada `ai`. Niveles `none`, `map` y `code`, este último con permiso en cada ejecución. Desde D-29, `bunji generate` usa `code` por defecto y `--llm` lo limita | Costo, privacidad, modelos pequeños y que no invente. Confirmada por el dev el 2026-12-31 |
