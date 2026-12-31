# Bunji

[English](README.en.md)

Bunji toma un repositorio de una aplicación web, la ejecuta en contenedores con datos ficticios y genera una
réplica navegable de ella, con un agente que guía al cliente dentro de la aplicación. Sirve para mostrar un sistema a
quien no tiene acceso a él (un cliente, un equipo nuevo) sin darle el código ni los datos reales. Bunji lee el
código y recorre la aplicación en marcha con un navegador para saber qué pantallas, formularios y validaciones tiene.

**Qué no hace:** no despliega la aplicación para producción, no migra ni conserva datos reales, no corrige el código del
proyecto y no garantiza que todo proyecto arranque: cuando no sabe seguir, pregunta o se detiene y lo dice.

> Estado: beta. Las cifras de qué proyectos funcionan sin modelo están en `docs/bitacora/corrida-proyectos-reales.md`.

## Requisitos

- **Docker** con Compose v2 y Buildx, con el **almacén de imágenes de containerd**. En `/etc/docker/daemon.json`:
  `{"features": {"containerd-snapshotter": true}}` y reinicia Docker. Con el almacén clásico, Railpack falla.
- **Railpack 0.43.0** en el `PATH` (<https://railpack.com>).
- **git** y **Go 1.26** o posterior, para instalar desde el código.
- **Memoria y disco:** depende del proyecto. Como orientación, no medida: 8 GB de RAM y 30 GB libres; las imágenes y la
  caché de las construcciones crecen con cada proyecto. Cada contenedor se limita con `limits.memory_mb`, `limits.cpus` y
  `limits.pids`.
- El navegador de la exploración (Chromium) va en una imagen de Docker: no hace falta instalarlo.

## Instalación desde el código

```sh
git clone https://github.com/camtordev/camtidev.git bunji
cd bunji
go build -o bin/ ./cmd/bunji ./cmd/bunji-replica
export PATH="$PWD/bin:$PATH"
bunji --help
```

`bunji-replica` es el servidor de la réplica. `bunji package` lo mete en una imagen `bunji-replica:<versión>` la primera
vez, desde el binario que está junto a `bunji` o en el `PATH`.

## Recorrido completo con el proyecto de demostración

`testdata/fixtures/f-demo` es un CRM pequeño en Node con dos roles. `bunji generate` necesita la raíz de un repositorio
git, así que primero se copia:

```sh
cp -r testdata/fixtures/f-demo /tmp/f-demo && cd /tmp/f-demo
git init -q && git add -A && git commit -qm demo
```

Antes de seguir, elige el modelo en `.bunji/config.yml` (ver la sección siguiente) y define su clave si la necesita.
Sin clave, `bunji generate` solo lee el código: deja un cerebro con las pantallas y los campos que encuentra, sin arrancar la aplicación.

**Si ya tienes tu aplicación encendida**, es lo más rápido y lo que da el mejor cerebro. No usa Docker ni clave; necesita Chrome, Chromium,
Edge o Brave:

```sh
bunji generate --app http://localhost:3000 --html
```

Entra con el primer usuario de cada rol de `.bunji/config.yml`, o con los de `--users usuarios.json`
(`[{"role":"admin","user":"a@b.c","password":"…"}]`). Bunji no envía formularios, salvo el del login, y solo abre las páginas cuyo código
demuestra que no escriben. Aun así, usa datos de prueba: ninguna comprobación del código es perfecta.

**Pregunta al cerebro.** El asistente solo usa el `.bto`; sin `--brain` toma el de la última ejecución:

```sh
bunji ask "¿cómo creo un cliente?"
```

```sh
bunji serve
```

`serve` abre la guía con el chat en `http://127.0.0.1:8090` y da una API a otros programas o a otro LLM: `GET /api/map`,
`GET /api/topics/<id>`, `GET /api/search?q=…` y `POST /api/ask` con `{"question":"…","role":"…","screen":"/ruta"}`. La clave del modelo se queda en
ese proceso. Sin modelo (`--llm none`) responde solo a lo que se pregunta casi con las palabras del sistema.

**Si no la tienes encendida**, `bunji generate` la enciende en Docker y hace el mismo cerebro. Para visitarla usa el navegador de esta
máquina; sin él, el cerebro sale solo del código.

La réplica navegable es una opción aparte, y tarda más. Estos son sus pasos:

1. **Generar** el cerebro y la réplica, dejando el sistema en marcha para empaquetarlo después:

   ```sh
   bunji generate --replica --keep-running
   ```

   Se ve una línea por etapa (`▶ etapa…`, `✓ etapa (… ms)` o `↷ etapa (en caché)`) y al final el análisis y su commit,
   la carpeta de trabajo (`Espacio de trabajo: …`), el cerebro (`Cerebro: …`) y cómo detener el sistema
   (`docker compose -p … down`). El cerebro es un archivo `.bto` que une lo leído en el código con lo visto en la aplicación. Con `--html` escribe además una página del cerebro.

2. **Revisar** lo que verá el cliente:

   ```sh
   bunji review                 # lista los pendientes
   bunji review --hide <id> --accept <id> --write
   ```

   Muestra `Pendientes de revisión: N (sin decidir: M)`. Con `--write` guarda las decisiones en `.bunji/review.yml`;
   `bunji generate --replica` las publica.

3. **Empaquetar** el sistema que quedó en marcha:

   ```sh
   bunji package --out /tmp/f-demo-paquete
   ```

   Termina con `Paquete <versión> listo en <carpeta>`. Si quedan pendientes sin decidir, lo avisa.

4. **Desplegar** el paquete con Docker en esta máquina:

   ```sh
   bunji deploy /tmp/f-demo-paquete --dir /tmp/f-demo-despliegue
   ```

   Termina con `Versión <versión> desplegada en el puerto 8080.` (el puerto está en `deploy.yml` de esa carpeta).
   `bunji deploy --rollback <versión> --dir …` vuelve a una versión anterior.

`bunji status` muestra el estado de la última ejecución y `bunji cost`, los tokens gastados y su costo.

## Configuración: `.bunji/config.yml`

El esquema completo está en `schemas/config.schema.json`. Un ejemplo comentado:

```yaml
version: 1
language: es              # idioma de la réplica y de su agente: es o en

llm:
  # Elige UNA de las tres variantes. Los nombres de modelo son ejemplos: comprueba los vigentes con tu proveedor.

  # 1. Claude (Anthropic). La clave va en la variable ANTHROPIC_API_KEY, nunca en este archivo.
  provider: anthropic
  model: <modelo-fuerte>          # modelo fuerte
  fast_model: <modelo-barato>     # modelo barato para las consultas cortas (opcional)

  # 2. Un proveedor compatible con OpenAI, como DeepSeek o GLM:
  # provider: openai
  # base_url: https://api.deepseek.com/v1     # GLM: https://open.bigmodel.cn/api/paas/v4
  # model: deepseek-chat                      # GLM: glm-4.6
  # api_key_env: DEEPSEEK_API_KEY             # variable con la clave (por defecto OPENAI_API_KEY)

  # 3. Un modelo de esta máquina con Ollama o llama.cpp: sin clave, y el código no sale de la máquina.
  # provider: openai
  # base_url: http://localhost:11434/v1
  # model: qwen3:4b
  # timeout_seconds: 900    # plazo de cada petición; por defecto 600 con un servidor local y 120 con otro
  # agent: auto             # auto (por defecto): con un modelo local no se usa el agente libre, solo se le
  #                         # pide elegir; always o never para decidirlo tú

budget:
  run_tokens: 2000000       # tope de tokens de toda la ejecución; 0 es sin tope

roles:                      # usuarios de prueba con los que Bunji entra; contraseñas ficticias
  - name: admin
    users:
      - login: admin@f-demo.test
        password: demo-admin

# seed:
#   commands:               # órdenes propias para cargar los datos (sustituyen a las que Bunji detecta)
#     - php artisan db:seed

# explore:
#   timeout_minutes: 40     # tiempo de la exploración; sin esto, 30 minutos
#   max_states: 500         # pantallas y estados como mucho; sin esto, según el tamaño de la aplicación

limits:
  memory_mb: 2048           # memoria de cada contenedor
```

Otras secciones (`env`, `processes`, `exclude_paths`, `seed.rows_per_table`, `limits.max_repo_mb`) se describen en el
esquema.

## Si se detiene

- **Preguntas.** Cuando Bunji no sabe algo (una variable sin valor, cómo arranca un componente, con qué orden se cargan
  los datos, con qué usuario se entra), lo pregunta en la terminal con el error que lo originó. Las respuestas quedan en
  la receta, en `answers`, y no se vuelven a preguntar. Sin nadie delante (sin terminal), se detiene con
  `falta una respuesta del dev para …`: añade la respuesta en `.bunji/recipe.yml`, en `answers`, y vuelve a ejecutar.
  Las contraseñas no se guardan en la receta: la pregunta dice en qué variable de entorno ponerlas.
- **Registros.** Cada ejecución tiene su carpeta en la caché del usuario (`~/.cache/bunji/<clave>/` en Linux,
  `~/Library/Caches/bunji/<clave>/` en macOS); la línea `Espacio de trabajo:` la dice. Los registros de cada etapa están
  en `logs/<etapa>.log`, y `bunji status` los nombra.
- **Repetir.** `bunji generate` vuelve a usar lo que ya está hecho y repite desde la etapa que cambió. `--force` lo
  rehace todo. Un fallo de la máquina (disco lleno, red caída, límite de descargas) se dice como tal: arréglalo y vuelve
  a ejecutar.

## Seguridad

- **Qué se ejecuta:** el código del proyecto, sus dependencias y sus órdenes de datos, siempre dentro de contenedores
  de Docker con límites de memoria, procesos y CPU y sin privilegios. Construir necesita descargar dependencias. Bunji
  nunca escribe en el repositorio salvo cuando se lo pides (`review --write`); trabaja sobre una copia.
- **Dónde:** en tu máquina, con tu Docker. Nada se sube a otro servidor salvo lo que se envía al modelo.
- **Qué se envía al modelo:** fragmentos de los registros de construcción y arranque, partes del código que el agente
  pide leer, los campos de los formularios, los nombres de las columnas y los textos de las pantallas. Antes de enviarlos,
  Bunji tapa lo que parece una clave o un token. La clave del modelo solo se lee de la variable de entorno que configures.
  Con un modelo de tu máquina (`base_url` local), nada de eso sale de ella.
- Las contraseñas de `roles` son de usuarios ficticios: no pongas credenciales reales.

## Licencia

FSL-1.1-ALv2 (Functional Source License, con paso a Apache 2.0 a los dos años de cada versión), según ADR-003 en
`docs/spec/02-decisiones-de-arquitectura-adr.md`. Uso libre, también comercial, salvo para competir con Bunji.
