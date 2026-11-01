# Modelo de amenazas

Referencias: OWASP Top 10 para aplicaciones LLM (2025) para el agente, y prácticas para contenedores con código no confiable. Cada amenaza remite a la historia que verifica su mitigación.

**Límites de confianza:** el navegador del cliente final (no confiable), el servidor de réplica (confiable), los contenedores de la aplicación (código del dev, no confiable frente al servidor), el proveedor LLM (externo) y la máquina del dev durante la generación.

| ID | Amenaza | Mitigación | Verificación |
| --- | --- | --- | --- |
| AM-01 | Un usuario de la réplica explota una vulnerabilidad de la app del dev para escapar del contenedor | runc endurecido, red sin salida, límites de recursos, gVisor opcional (ADR-026) | HU-REP-11 |
| AM-02 | Abuso de la API de Docker desde el servidor de réplica | Proxy del socket con lista blanca y restricción de montajes, nunca expuesto a la red pública (ADR-025) | HU-REP-11 |
| AM-03 | Acceso no autorizado a la réplica y exposición del sistema del dev | Token revocable por cliente, autenticación básica opcional (ADR-027) | HU-REP-10 |
| AM-04 | Consumo ilimitado de sesiones o de LLM (LLM10) | Máximo de sesiones, límites del agente, límite de tasa por token | HU-REP-05, HU-AGE-07, HU-REP-10 |
| AM-05 | Inyección de instrucciones desde la app o desde el cliente (LLM01) | Contenido capturado tratado como dato; herramientas de solo lectura; respuestas validadas contra referencias del modelo | HU-EXP-09, HU-AGE-04, HU-AGE-08 |
| AM-06 | Fuga de secretos o de instrucciones internas (LLM02, LLM07) | API key solo en el servidor; sin secretos en las instrucciones del agente; modelo publicado sin código ni pantallas ocultas | HU-EMP-03, HU-AGE-08, RP-07 |
| AM-07 | Salida insegura del agente, por ejemplo XSS en el widget (LLM05) | Respuestas renderizadas como texto o Markdown saneado; Content-Security-Policy en el widget | HU-AGE-10 |
| AM-08 | Agencia excesiva (LLM06) | El agente no tiene herramientas que actúen: solo consulta el modelo y resalta elementos (ADR-009) | HU-AGE-01 |
| AM-09 | Robo de la clave del certificado propio | Solo es de confianza dentro del sandbox; nunca se instala en el host ni en el navegador del cliente; archivo con permisos restringidos | HU-SIM-01 |
| AM-10 | Filtración de datos reales | Solo datos ficticios; nunca se conecta a bases del dev | HU-DAT-01 |
| AM-11 | Secretos en logs | Enmascarado de valores con forma de secreto | HU-ORQ-04 |
| AM-12 | Componentes del paquete alterados | Imágenes por digest, manifiesto con hashes y verificación de integridad. Firma de imágenes posterior al MVP | HU-EMP-01 |
| AM-13 | Código de terceros ejecutado en la máquina del dev al analizar un repo ajeno | Contenedores aislados sin salida a internet y con límites | HU-EJE-09 |
