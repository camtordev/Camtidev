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

**Integración continua (ADR-030):** GitHub Actions ejecuta las pruebas U, I y A en cada push, con Docker disponible en el runner. Las pruebas E no corren en CI porque usan un LLM real y tienen costo.
