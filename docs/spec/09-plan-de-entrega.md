# Plan de entrega

Construcción horizontal, módulo por módulo en el orden de sus dependencias (ADR-029). **Regla de avance:** un hito termina cuando todas sus historias pasan sus pruebas en la integración continua y la suite completa sigue en verde. No se empieza un hito con el anterior incompleto, salvo H1 a H4, que pueden avanzar con H0 en curso y sin fallos (D-08); H5 no empieza hasta que P1 cumpla su criterio de éxito.

| Hito | Contenido | Historias |
| --- | --- | --- |
| H0 | Prototipo P1 (Fase 0); condición para seguir | — |
| H1 | Fundaciones: estructura del repo, GitHub Actions, fixtures, esquemas, prueba de reglas de dependencia y módulos transversales | HU-ORQ-01 a 04, HU-LLM-01 a 05, HU-OBS-01 a 03, HU-CLI-05, HU-CLI-06 |
| H2 | Entrada del proyecto | HU-CLI-01 a 04, HU-ING-01 a 04 |
| H3 | Modelo del sistema (contrato que usan los siguientes) | HU-MOD-01 a 05 |
| H4 | Análisis estático | HU-ANA-01, HU-ANA-04 a 06 |
| H5 | Ejecución, datos y simuladores | HU-EJE-01 a 09, HU-DAT-01 a 05, HU-SIM-01 a 05 |
| H6 | Análisis en ejecución y exploración | HU-ANA-02, HU-ANA-03, HU-EXP-01 a 09 |
| H7 | Revisión y empaquetado | HU-REV-01 a 05, HU-EMP-01 a 05 |
| H8 | Servidor de réplica y agente | HU-REP-01 a 11, HU-AGE-01 a 10 |
| H9 | Regeneración | HU-REG-01 a 04 |
| H10 | Validación con proyectos reales: los tres del dev más uno open source en Python o Node (a elegir antes de este hito); pruebas tipo E; mediciones que fijan los umbrales de RP-09 | — |

**Posteriores al MVP:** HU-EMP-06 (servicio hospedado) y HU-LLM-06 (caché de prompts).

**Integración continua suspendida (D-15):** por decisión del dueño se retira el workflow de GitHub Actions hasta nuevo aviso. Los hitos se cierran con la suite completa (U, I y A) en verde en local; las pruebas que no pueden correr en la sesión en la nube (BL-001, BL-002) se ejecutan en una máquina con red normal antes de cerrar el hito. El texto siguiente queda como registro de ADR-030.

**Integración continua (ADR-030):** GitHub Actions ejecuta las pruebas U, I y A en cada push, con Docker disponible en el runner. Las pruebas E no corren en CI porque usan un LLM real y tienen costo.

### MVP reducido (D-09) — revocado por D-14

**D-14:** el dueño revoca el recorte. El MVP vuelve a ser el plan completo H1–H10 de esta sección (todas las historias marcadas MVP en los módulos). Lo construido durante el MVP reducido se conserva y cuenta para sus hitos; las historias que quedaron "fuera del MVP reducido" vuelven a ser parte del MVP. Se mantienen D-10 (historias completas con todas sus pruebas), D-12 y D-13 (P1 cerrado con 2 proyectos; `f-demo` como app de demo). El texto siguiente queda como registro histórico.


Aprobado por el dueño por presupuesto (unos 60 USD). Reemplaza el orden H1–H10 para el MVP: se construye un solo recorrido demostrable de punta a punta sobre un stack, con pruebas solo de lo esencial. Lo de H1 ya hecho (pasarela LLM, telemetría, orquestador, CLI, archtest, CI) se conserva. El resto de la especificación queda como objetivo posterior al MVP.

| Paso | Qué hace | Historias (núcleo) |
| --- | --- | --- |
| 1. `generate` | Ingesta en copia aislada y clave de análisis; cascada de P1 (compose, Railpack, preguntas) con receta reproducible; datos con los seeders del proyecto y usuarios de prueba declarados en `config.yml` | HU-CLI-03, HU-CLI-04, HU-ING-01, HU-ING-03, HU-EJE-01, HU-EJE-02, HU-EJE-04 a 06, HU-DAT-02, HU-DAT-04 |
| 2. Exploración mínima | chromedp con un rol: rutas por enlaces, formularios, fallos técnicos y capturas | HU-EXP-01, HU-EXP-05, HU-EXP-06, HU-EXP-09 |
| 3. Modelo | JSON canónico con pantallas, campos, acciones y transiciones; consultas para el agente | HU-MOD-01, HU-MOD-02, HU-MOD-04, HU-MOD-05 |
| 4. `camtidev-replica` | Proxy inverso a la app levantada, inyección del widget, agente que responde desde el modelo por SSE, con abstención y salida saneada | HU-REP-07, HU-REP-08, HU-REP-10 (acceso con token, D-12), HU-AGE-01, HU-AGE-03, HU-AGE-04, HU-AGE-08, HU-AGE-10 |

**Alcance y calidad (D-10):** cada historia del recorrido se implementa completa, con todos sus criterios y sus pruebas U, I y A (salvo las diferidas por D-04), no solo su núcleo. La app de demo del recorrido era `inertiajs/pingcrm`; por D-13, como no se puede construir en la sesión (BL-001), la demo es una app sintética pequeña en `testdata/fixtures/f-demo` (Node con pantallas, login, 2 roles y formularios con validación). La versión original decía: la app de demo del recorrido es `inertiajs/pingcrm` (Laravel + Vue, login y CRUD), uno de los repos públicos de P1. La condición de D-08 se mantiene: la ejecución en el producto (paso 1) no empieza hasta que P1 cumpla su criterio. La prueba con el LLM real (tipo E) se hace al final, cuando el dev entregue la key.

**Fuera del MVP reducido:** simuladores (HU-SIM), datos sintéticos y clonación por sesión (HU-DAT-03, HU-DAT-05), sesiones aisladas por cliente (HU-REP-01 a 06, 09 y 11), revisión (HU-REV), empaquetado y despliegue (HU-EMP), regeneración (HU-REG), introspección, OpenAPI, tree-sitter y extractor LLM (HU-ANA-02 a 06), inglés (solo español) y los reportes JSON por historia en `docs/bitacora/pruebas/` (basta el resumen en la bitácora). Sin agentes en paralelo.
