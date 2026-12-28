# Bunji — encargo final

Es el último encargo antes de la beta. **Sustituye a `docs/encargo-2.md`:** contiene sus siete tareas y lo que falta para que alguien pueda usar Bunji.
Trabaja sobre tu última copia **después de aplicarle los cambios del anexo** (rama `claude/beautiful-wozniak-5stryr`). Valen las reglas de `docs/encargo.md`: soluciones
generales, una prueba que falle sin cada arreglo, sin dependencias nuevas y sin cambiar pruebas existentes.

## Cuándo está terminado

Bunji pasa a beta cuando se cumple esto. **Nada que no ayude a cumplirlo entra en este encargo.**

1. Sin ningún modelo, entran todos los usuarios en al menos 6 de los 10 proyectos de la octava ronda (hoy, 3).
2. Con un modelo local pequeño, el resultado no es peor que sin modelo, y ningún fallo suyo detiene la corrida.
3. Una persona que no conoce el proyecto lo instala y genera una réplica siguiendo solo la guía.
4. Las pruebas unitarias, el análisis de código y las pruebas con Docker pasan.

Los puntos 1, 2 y 4 los medimos aquí. No declares cumplida una meta que no hayas podido medir.

## Cómo entregar

Dos entregas, para no alargarlo. Cada una con un solo `.diff` contra tu copia con el anexo ya aplicado, un resumen corto y qué ejecutaste y qué no.

- **Entrega A:** bloque 1 completo.
- **Entrega B:** bloques 2 y 3, encima de la A.

Si algo no cabe en el plazo, deja fuera las tareas 5 y 7 antes que cualquier otra, y dilo.

## Bloque 1 — Que funcione sin modelo

Diez proyectos sin ningún modelo: terminan 7 y entran todos los usuarios en 3. Con un modelo capaz, 8 y 8. Lo que más falla es que **los datos no se
cargan**. La tabla está al final de `docs/bitacora/corrida-proyectos-reales.md`.

### Tarea 1 — Comandos de datos de Laravel (E-115). La más valiosa

Los comandos que el desarrollador escribe en `seed.commands` se ejecutan tal cual. Casos reales:

- `php artisan db:seed` sin migrar antes: `Base table or view not found: 1146 Table 'app.users' doesn't exist`.
- `php artisan migrate --seed`: `WARN  Command cancelled.`, porque pide confirmación en producción.

Se quiere: si un comando falla porque falta una tabla, migrar con el comando del adaptador y repetirlo; si se cancela por la confirmación, repetirlo
con `--force`. Solo como reacción al fallo, sin cambiar el comando que funciona. Mira si Rails, Django, Prisma y Sequelize tienen el mismo caso de
las tablas y resuélvelo para todos en el mismo sitio. Empieza por `internal/seed/prepare.go` y `adapter.go`.

### Tarea 2 — Dirección de la base al construir (E-116)

`npm install` ejecuta `prisma generate` y falla: `PrismaConfigEnvError: Missing required environment variable: DATABASE_URL`. No se inventan
direcciones de bases, pero aquí no hace falta: el sandbox sabe cuál tendrá la aplicación al arrancar (`sandbox.GenerateEnv`). Si la construcción falla
porque falta la variable de la base, dar esa misma. Debe ser una candidata más de `candidates.go`. Si la receta no tiene base de datos, ninguna.

### Tarea 3 — Lo que falta en la imagen, dicho por los datos (E-117)

El comando de datos de `internara` se detiene porque a la imagen le faltan `gd` e `intl`. El error guardado es solo la última línea (`Pre-flight audit
failed. Please fix the issues above`) y la causa está más arriba. Se quiere: conservar la causa (mira `internal/workbench/log.go`), sacar de ella
las mismas candidatas que en la construcción (extensiones de PHP y paquetes del sistema) y aplicarlas con `ready.Recipe.Amend`, que reconstruye. Una
sola reconstrucción por esta vía.

### Tarea 4 — Claves que una librería exige sin nombrarlas (E-118)

`Error: username is required` viene de `require('twilio')(process.env.TWILIO_ACCOUNT_SID, ...)`. La traza dice en qué archivo y línea del proyecto. Se
quiere: leer en esa zona del código las variables de entorno sin valor y proponerlas como candidata. Algunas tienen formato (`TWILIO_ACCOUNT_SID`
empieza por `AC`): una tabla corta de formatos conocidos basta. Nunca valores de cuentas reales.

### Tarea 5 — Reglas falsas en Rails y valores únicos en Django

Las dos propuestas que escribiste en la entrega 6. Adelante con el código: las probaremos aquí con las aplicaciones en marcha.

### Tarea 6 — Datos que son nombres de archivo (E-119)

`image_tag "#{bill.icon}.png"`: Bunji puso «casa» en `bills.icon`, ese archivo no existe y la portada da 500. Se quiere: si el código arma el nombre de
un recurso con una columna, elegir entre los archivos que hay (`app/assets/images/*.png`). Mira cómo `internal/seed/synth` recibe ya los valores
que el código declara para una columna, y hazlo por la misma vía. Vale para Rails, Blade, plantillas de Django y JSX.

### Tarea 7 — No repetir un arranque idéntico (E-120)

`WorkHub-AI` (TensorFlow) no responde en 3 minutos. Sin modelo, Bunji repite cinco veces el mismo arranque sin cambiar la receta: 18 minutos
perdidos. Se quiere: si la reparación no cambió la receta, no volver a construir ni arrancar; y si al acabar el plazo el proceso sigue vivo y
escribiendo en su registro, esperar una vez más, con un límite.

## Bloque 2 — Un modelo local y pequeño

No se entrena nada ni se mete un modelo dentro de Bunji: se usa uno abierto que corre en la máquina del desarrollador, con Ollama o llama.cpp, que
hablan el mismo formato que OpenAI. Así funciona sin clave y sin que el código salga de su máquina.

### Tarea 8 — Conectarlo

- `provider: openai` con `base_url: http://localhost:11434/v1` tiene que funcionar **sin clave** cuando la dirección es de la propia máquina. Con
  cualquier otra dirección, la clave se sigue exigiendo. Mira `internal/config/config.go` y `internal/llm/config.go`.
- Un modelo en CPU tarda: medimos 110 tokens de entrada y 10 de salida por segundo. El plazo por petición debe poder configurarse, con un valor
  mayor por defecto para una dirección local.
- Algunos modelos escriben un bloque `<think>` o rodean el JSON con texto o con marcas de código. Aceptarlo si dentro hay un JSON válido.

### Tarea 9 — Pedirle solo lo que sabe hacer

En la prueba con Qwen3 de 4B, el agente libre no sirvió: donde debía escribir una búsqueda, copió el ejemplo de las instrucciones («regular
expression»). En cambio, elegir entre opciones es una tarea para la que sí puede valer.

- Nueva opción `llm.agent: auto | always | never`. Con `auto`, el agente libre (`internal/ready` y `LLMRepairer`) se usa solo con modelos que no son
  locales. Las consultas cortas (elegir reparación, rellenar un formulario, nombrar una columna) se hacen siempre.
- Quitar de las instrucciones los ejemplos que se pueden copiar tal cual, o rechazar una respuesta que los repite.
- Limitar el tamaño de lo que se envía en las consultas cortas: como mucho unos 2000 tokens, con la causa primero.
- Dos respuestas seguidas que no valen apagan el modelo para esa etapa y Bunji sigue solo. Nunca detienen la corrida.

Prueba que se pide: un proveedor simulado que contesta mal de todas las formas anteriores, y la corrida termina igual que sin modelo.

## Bloque 3 — Que alguien pueda usarlo

### Tarea 10 — README y guía rápida

`README.md` está **vacío**. Escribir en español, y una versión en inglés en `README.en.md`:

- qué es, en tres frases, y qué no hace;
- requisitos (Docker con el almacén de containerd, Railpack, memoria y disco) e instalación desde el código;
- el recorrido completo sobre `testdata/fixtures/f-demo`: `generate`, `review`, `package` y `deploy`, con lo que debe verse en cada paso;
- un `.bunji/config.yml` comentado, con tres variantes de modelo: Claude, uno compatible con OpenAI (DeepSeek o GLM) y uno local. Los nombres de
  modelos, como ejemplo, con el aviso de comprobar los vigentes;
- qué hacer si se detiene: las preguntas, dónde están los registros y cómo repetir;
- seguridad: qué se ejecuta, dónde, y qué se envía al modelo.

Cada comando y cada opción tienen que existir: compruébalos en `internal/cli` y en los esquemas de `schemas/`. La licencia es la de ADR-003.

### Tarea 11 — Mensajes de error que ayudan

Repasa lo que ve la persona cuando la corrida se detiene (`internal/cli`, `i18n`): qué pasó, en qué proyecto o servicio y qué puede hacer. Ejemplo
real y malo: pide «una respuesta para build.app» y como motivo pega un aviso de TensorFlow que no es la causa. Elegir la línea que
detuvo el proceso, no la última que se parece a un error.

## Fuera de este encargo

`bunji init` y las imágenes por registro; la gramática de Ruby (BL-004) y los textos de la réplica (BL-003); entrenar un modelo; más velocidad de
exploración; funciones nuevas de la réplica. Se verán después de la beta.

## Avisos de la revisión

- Un cambio que no arregla nada no debe quedarse: hay que volver a la receta o al dato anterior.
- Un registro trae avisos que no son la causa (`warn`, `retry`, librerías de tarjeta gráfica). Antes de actuar sobre una línea, comprueba que es la
  que detuvo el proceso.
