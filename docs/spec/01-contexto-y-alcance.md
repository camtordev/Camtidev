# Contexto y alcance

Herramienta para devs y agencias que entregan software web a medida: a partir del repositorio, genera una **réplica navegable del sistema real** (ejecutado con datos ficticios) y un **agente** que guía al cliente final dentro de ella.

- **Problema:** capacitar al cliente y responder sus dudas de uso consume tiempo, y la explicación se pierde o se desactualiza.
- **Usuario que instala:** dev o agencia. **Usuario final:** el cliente del dev.
- **Dos programas:** la CLI de generación, que corre en la máquina del dev, y el servidor de réplica, que se despliega para el cliente. Comparten solo el modelo del sistema.
- **Entrada:** repo remoto en un commit, rama o tag, o proyecto git local en un commit o en su estado actual; más proveedor, modelo y API key del LLM del dev.
- **Alcance del MVP:** solo aplicaciones web; réplica en contenedores; idiomas español e inglés; agente que guía y explica, nunca actúa en el sistema real.
- **Fuera del MVP:** escritorio, móvil, video, réplica en WebAssembly, servicio hospedado, informe de calidad para el dev, interfaz web de revisión.
- **Supuesto S1:** el costo de capacitación posterior a la entrega existe y vale la pena resolverlo. Se valida usando la herramienta en proyectos propios.
