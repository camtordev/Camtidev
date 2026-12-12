# Convenciones de pruebas y protocolo de verificación

Cada criterio de aceptación tiene al menos una prueba, y una historia solo está terminada cuando todas sus pruebas pasan.

**Nomenclatura:** HU-XXX-NN es la historia, CA-XXX-NN.n su criterio de aceptación y T-XXX-NN.n la prueba. Cada prueba indica el criterio que verifica.

**Tipos de prueba:**

| Código | Tipo | Alcance | LLM | Cuándo se ejecuta |
| --- | --- | --- | --- | --- |
| U | Unitaria | Una función o componente aislado; sin red ni Docker | Simulado | En cada cambio |
| I | Integración | Varios componentes con Docker real (contenedores, base de datos, navegador) | Simulado | En cada cambio del módulo |
| A | Aceptación | Flujo completo de la historia sobre un fixture | Simulado | Al terminar la historia |
| E | Evaluación | Comportamiento medido contra un umbral | Real | Bajo demanda; no bloquea salvo que se indique |

**Fixtures** (repos de prueba sintéticos, mínimos y deterministas, versionados junto a la herramienta):

| ID | Contenido |
| --- | --- |
| F-LAR | Laravel: login propio, 2 roles, CRUD con FormRequest (`required`, `email`, `unique`), una cola, una tarea programada cada minuto que deja una fila en una tabla y seeders |
| F-RS | React + Spring: SPA con la URL de la API en variable de compilación, JWT, 2 roles, Bean Validation, sin docker-compose |
| F-CMP | Proyecto con `docker-compose.yml` funcional |
| F-INC | Proyecto incompleto: una ruta que responde 500, una pantalla con error de JavaScript y una ruta declarada sin enlace |
| F-OAU | Login con Google por OAuth, en dos variantes: proveedor configurable por entorno y URLs fijas en el código |
| F-2FA | Verificación por código de correo, por SMS y por TOTP |
| F-EXT | Llamadas a una pasarela de pagos y a un servicio de mapas |
| F-NOS | Sin seeders, con llaves foráneas, restricciones `unique` y `check` |
| F-SUB | Repo con un submódulo |
| F-PRV | Repo privado servido por un servidor git local con credenciales |
| F-UNK | Framework sin adaptador |
| F-INJ | Interfaz con textos que contienen instrucciones dirigidas al agente |

Los proyectos reales del dev (React + Spring y Laravel) se usan solo en prototipos y en pruebas tipo E, fuera de la suite automática.

**Dobles de prueba:**

- **Proveedor LLM simulado:** respuestas grabadas por prompt, deterministas; configurable para devolver errores, JSON inválido o demoras.
- **Reloj controlable:** para inactividad, expiraciones y límites diarios.

**Protocolo para agentes de IA (definición de terminado):**

1. Implementar la historia y sus pruebas con los IDs indicados.
2. Ejecutar las pruebas U, I y A de la historia, más toda la suite del módulo como regresión.
3. Reportar cada prueba con ID, resultado, duración y evidencia (salida o captura), en JSON y en un resumen legible.
4. La historia queda terminada solo si todas pasan.
5. Prohibido modificar una prueba o un criterio para que pase sin aprobación humana explícita. Si un criterio parece incorrecto, se reporta en lugar de cambiarlo.
6. Las pruebas U, I y A son deterministas: sin red externa, sin hora real y sin LLM real.
7. Las pruebas E se ejecutan cuando se pidan y reportan la métrica obtenida frente a su umbral.

**Pruebas diferidas (D-04):** una prueba que depende de un módulo de un hito posterior se marca como diferida y se ejecuta al cerrar ese hito. En la bitácora y en `docs/bitacora/pruebas/` queda con resultado "diferida" hasta entonces. Un hito no se da por terminado con pruebas diferidas de su propio alcance.

**Modo de trabajo continuo (ADR-032):** Claude Code avanza de H0 a H10 sin esperar aprobación entre hitos. Solo se detiene si P1 no cumple su criterio de éxito o si no queda trabajo independiente de un bloqueo abierto.

**Bitácora** (en `docs/bitacora/`, en español):

- `README.md`: índice y estado por hito (historias completadas, resultado de pruebas, bloqueos abiertos).
- Un archivo por módulo, escrito al terminarlo: historias completadas con sus pruebas y resultados; paquetes y archivos creados; tipos, interfaces, funciones y métodos exportados con lo que hace cada uno; integraciones con otros módulos y sus pruebas; decisiones tomadas dentro del margen de la especificación; problemas encontrados.
- `bloqueos.md`: cada bloqueo con ID, historia afectada, descripción, análisis, opciones posibles y qué se hizo mientras tanto.

**Ante un bloqueo** (criterio que parece incorrecto, prueba que no puede pasar sin cambiar su criterio, decisión que la especificación no cubre, dependencia fuera del stack): se registra en `bloqueos.md`, se continúa con las historias que no dependen de él y nunca se resuelve cambiando pruebas, criterios o ADR.

**Integración y prueba final:** al terminar cada hito se ejecutan las pruebas de integración entre sus módulos y los anteriores, más la suite completa. La prueba final recorre el flujo de punta a punta sobre F-LAR y F-RS: generar, revisar, empaquetar, desplegar, abrir la réplica con token y guiar con el agente usando el LLM simulado. La validación de H10 con proyectos reales requiere que el dev provea esos proyectos y su API key.
