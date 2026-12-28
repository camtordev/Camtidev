# Bunji — segundo encargo

El primero está revisado e integrado en la rama `claude/beautiful-wozniak-5stryr`. **Trabaja sobre esa rama, no sobre tu copia:** se corrigieron
varios fallos (E-111 a E-114 en `docs/bitacora/registro-de-errores.md`). Mismas reglas y mismo formato de entrega que en `docs/encargo.md`.

## Qué dijo la medición

Diez proyectos sin ningún modelo: terminan 7, pero solo en 2 entran todos los usuarios. Con un modelo capaz, 8 y 8. Lo que más falla no es
construir ni la fila del usuario: **los datos no se cargan**, y sin tablas nadie entra. La tabla está al final de
`docs/bitacora/corrida-proyectos-reales.md`.

## Tarea 1 — Comandos de datos de Laravel (E-115). La más valiosa

Los comandos que el desarrollador escribe en `seed.commands` se ejecutan tal cual. Casos reales:

- `php artisan db:seed` sin migrar antes: `Base table or view not found: 1146 Table 'app.users' doesn't exist`.
- `php artisan migrate --seed`: `WARN  Command cancelled.`, porque pide confirmación en producción.

Se quiere: si un comando falla porque falta una tabla, migrar con el comando del adaptador y repetirlo; si se cancela por la confirmación, repetirlo
con `--force`. Solo como reacción al fallo, sin cambiar el comando que funciona. Mira si Rails, Django, Prisma y Sequelize tienen el mismo caso de
las tablas y resuélvelo para todos en el mismo sitio. Empieza por `internal/seed/prepare.go` y `adapter.go`.

## Tarea 2 — Dirección de la base al construir (E-116)

`npm install` ejecuta `prisma generate` y falla: `PrismaConfigEnvError: Missing required environment variable: DATABASE_URL`. No se inventan
direcciones de bases, pero aquí no hace falta: el sandbox sabe cuál tendrá la aplicación al arrancar (`sandbox.GenerateEnv`). Si la construcción falla
porque falta la variable de la base, dar esa misma. Debe ser una candidata más de `candidates.go`. Si la receta no tiene base de datos, ninguna.

## Tarea 3 — Lo que falta en la imagen, dicho por los datos (E-117)

El comando de datos de `internara` se detiene porque a la imagen le faltan `gd` e `intl`. El error guardado es solo la última línea (`Pre-flight audit
failed. Please fix the issues above`) y la causa está más arriba. Se quiere: conservar la causa (mira `internal/workbench/log.go`), sacar de ella
las mismas candidatas que en la construcción (extensiones de PHP y paquetes del sistema) y aplicarlas con `ready.Recipe.Amend`, que reconstruye. Una
sola reconstrucción por esta vía.

## Tarea 4 — Claves que una librería exige sin nombrarlas (E-118)

`Error: username is required` viene de `require('twilio')(process.env.TWILIO_ACCOUNT_SID, ...)`. La traza dice en qué archivo y línea del proyecto. Se
quiere: leer en esa zona del código las variables de entorno sin valor y proponerlas como candidata. Algunas tienen formato (`TWILIO_ACCOUNT_SID`
empieza por `AC`): una tabla corta de formatos conocidos basta. Nunca valores de cuentas reales.

## Tarea 5 — Reglas falsas en Rails y valores únicos en Django

Las dos propuestas que escribiste en la entrega 6. Adelante con el código: las probaremos aquí con las aplicaciones en marcha.

## Tarea 6 — Datos que son nombres de archivo (E-119)

`image_tag "#{bill.icon}.png"`: Bunji puso «casa» en `bills.icon`, ese archivo no existe y la portada da 500. Se quiere: si el código arma el nombre de
un recurso con una columna, elegir entre los archivos que hay (`app/assets/images/*.png`). Mira cómo `internal/seed/synth` recibe ya los valores
que el código declara para una columna, y hazlo por la misma vía. Vale para Rails, Blade, plantillas de Django y JSX.

## Tarea 7 — No repetir un arranque idéntico (E-120)

`WorkHub-AI` (TensorFlow) no responde en 3 minutos. Sin modelo, Bunji repite cinco veces el mismo arranque sin cambiar la receta: 18 minutos
perdidos. Se quiere: si la reparación no cambió la receta, no volver a construir ni arrancar; y si al acabar el plazo el proceso sigue vivo y
escribiendo en su registro, esperar una vez más, con un límite.

## Dos avisos de la revisión

- Un cambio que no arregla nada no debe quedarse: hay que volver a la receta o al dato anterior.
- Un registro trae avisos que no son la causa (`warn`, `retry`, librerías de tarjeta gráfica). Antes de actuar sobre una línea, comprueba que es la
  que detuvo el proceso.
