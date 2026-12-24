# Módulo: Ingesta de código

**Responsabilidad:** materializar el código en una copia aislada y exacta, y calcular su identidad. **Paso:** 3. **Depende de:** CLI y configuración.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-ING-01 | `ingest` | Copia en `os.UserCacheDir()/bunji/<clave>/ingest`; exclusión de `.env*` (salvo `.env.example`) al copiar; escrituras confinadas al espacio de trabajo |
| HU-ING-02 | `ingest` | `git submodule update --init --recursive` y `git lfs pull`, con verificación previa de `git lfs version` |
| HU-ING-03 | `ingest` | Clave = SHA-256 de URL normalizada, SHA, versión de la herramienta y hash del `config.yml` canónico; en estado actual se suma el hash de los archivos modificados |
| HU-ING-04 | `ingest`, `pipeline` | Limpieza al terminar y barrido de temporales huérfanos al arrancar; tamaño calculado antes de copiar |

### HU-ING-01 · Copia aislada sin secretos (MVP)

Como dev, quiero que el código se copie a un espacio aislado sin mis secretos, para que la herramienta nunca altere mi proyecto ni exponga credenciales.

- **CA-ING-01.1** Dado cualquier modo de entrada, cuando termina la ingesta, entonces el proyecto original no tiene ningún cambio.
- **CA-ING-01.2** Dado archivos `.env` o `.env.*` (excepto `.env.example`), cuando se materializa, entonces no se copian.
  > **D-20 (2026-12-24), ampliación de CA-ING-01.2, autorizada por el dueño:** la excepción incluye también `.env.sample`, `.env.dist` y
  > `.env.template`, otros nombres del mismo archivo de ejemplo. Cualquier otro `.env.*` sigue sin copiarse. Resuelve BL-014.
- **CA-ING-01.3** Dado la copia aislada, cuando la herramienta escribe archivos, entonces solo lo hace dentro de su propio espacio de trabajo.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ING-01.1 | 01.1 | I | F-LAR local; hash de todos los archivos y `git status` antes | Idénticos después, en los tres modos de entrada |
| T-ING-01.2 | 01.2 | U | Proyecto con `.env`, `.env.local` y `.env.example` | Solo `.env.example` existe en la copia |
| T-ING-01.3 | 01.3 | I | Monitorear escrituras del proceso durante la ingesta | Ninguna escritura fuera del espacio de trabajo |

### HU-ING-02 · Submódulos y Git LFS (MVP)

Como dev, quiero que se respeten submódulos y archivos LFS, para que la copia sea idéntica a mi proyecto.

- **CA-ING-02.1** Dado un repo con submódulos, cuando se materializa, entonces cada uno queda en el commit referenciado.
- **CA-ING-02.2** Dado archivos gestionados por Git LFS, cuando se materializa, entonces se descarga su contenido real, no el puntero.
- **CA-ING-02.3** Dado que Git LFS no está disponible en el sistema, cuando el repo lo requiere, entonces recibo un error claro antes de continuar.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ING-02.1 | 02.1 | I | F-SUB | El SHA del submódulo en la copia coincide con el referenciado |
| T-ING-02.2 | 02.2 | I | Repo de prueba con un binario en LFS | El archivo en la copia tiene el hash del binario real |
| T-ING-02.3 | 02.3 | I | Mismo repo en un entorno sin `git-lfs` | Código de salida ≠ 0; mensaje nombra Git LFS |

### HU-ING-03 · Identidad del análisis (MVP)

Como dev, quiero que cada análisis tenga una identidad determinista, para reutilizar resultados y reproducirlos.

Clave = repositorio + SHA + versión de la herramienta + hash de la configuración.

- **CA-ING-03.1** Dado el mismo repo, SHA, versión y configuración, cuando repito la ingesta, entonces la clave es idéntica.
- **CA-ING-03.2** Dado un cambio en cualquiera de los cuatro componentes, cuando repito la ingesta, entonces la clave cambia.
- **CA-ING-03.3** Dado el estado actual con cambios sin commitear, cuando se calcula la clave, entonces incluye el hash del contenido modificado y el análisis queda marcado como no reproducible.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ING-03.1 | 03.1 | U | Dos ingestas iguales | Claves iguales |
| T-ING-03.2 | 03.2 | U | Variar uno a uno los cuatro componentes | Cuatro claves distintas a la original |
| T-ING-03.3 | 03.3 | U | Dos cambios sin commitear distintos | Claves distintas; ambas con `reproducible: false` |

### HU-ING-04 · Limpieza y límites (MVP)

Como dev, quiero que la herramienta limpie lo que crea y respete un tamaño máximo, para no llenar mi disco.

- **CA-ING-04.1** Dado que la ejecución termina, con éxito o con error, cuando finaliza, entonces se eliminan los directorios temporales que no forman parte de la caché.
- **CA-ING-04.2** Dado un repo mayor al límite configurado, cuando se materializa, entonces se detiene con un error que indica el tamaño y el límite.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-ING-04.1 | 04.1 | I | Ejecución exitosa y otra interrumpida a la fuerza | En ambas, sin temporales huérfanos tras finalizar o al siguiente arranque |
| T-ING-04.2 | 04.2 | U | Límite de 1 MB y repo de 5 MB | Código de salida ≠ 0; mensaje con ambos tamaños |
