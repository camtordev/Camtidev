# Módulo `ingest`

Proyecto local en un commit o en su estado actual (HU-CLI-03), copia aislada sin secretos
(HU-ING-01) e identidad del análisis (HU-ING-03). Cableado en `bunji generate`, `status` y `cost`.

## Historias y pruebas

| Prueba | Tipo | Resultado | Prueba Go |
| --- | --- | --- | --- |
| T-CLI-03.1 | I | pasa | `TestCLI03_OriginalUnchanged` (commit, rama, estado actual) |
| T-CLI-03.2 | I | pasa | `TestCLI03_UncommittedChanges`, `cli` `TestGenerateLocalRepo` |
| T-CLI-03.3 | I | pasa | `TestCLI03_UntrackedAndIgnored` |
| T-CLI-03.4 | U | pasa | `TestCLI03_NotAGitRepository`, `cli` `TestCLI03_NotGitExit`, `cmd/bunji` `TestRunGenerateWiring` |
| T-ING-01.1 | I | pasa (modos locales) | `TestCLI03_OriginalUnchanged`, `cli` `TestGenerateLocalRepo` |
| T-ING-01.2 | U | pasa | `TestING01_EnvFilesNotCopied` |
| T-ING-01.3 | I | pasa | `TestING01_WritesOnlyInWorkspace`, `TestING01_ArchiveCannotEscape` |
| T-ING-03.1 | U | pasa | `TestING03_SameInputsSameKey` |
| T-ING-03.2 | U | pasa | `TestING03_EachComponentChangesKey` |
| T-ING-03.3 | U | pasa | `TestING03_DirtyStateKey` |

- Extra I: `TestCLI03_CommitContent`, `TestING03_CleanStateMatchesCommit`, `TestIngestErrors`,
  `cli` `TestGenerateCommitRef`, `TestGenerateLocalRepo` (status lee run.json; segunda ejecución en
  caché).
- Mutación verificada: sin `--no-optional-locks`/`GIT_OPTIONAL_LOCKS=0`, T-CLI-03.1 falla (git status
  reescribe `.git/index`).
- Suite U e I de `ingest`, `config` y `cli` en verde, también con `-race`.
- Resultados en JSON: `pruebas/HU-CLI-03.json`, `pruebas/HU-ING-01.json`, `pruebas/HU-ING-03.json`.

## Paquetes y archivos

- `internal/ingest/`: `doc.go`, `ingest.go` (tipos, `New`, `Identify`, `Materialize`), `git.go`
  (ejecución de git), `key.go`, `exclude.go`, `commit.go` (git archive y extracción), `worktree.go`
  (estado actual, cambios, verificación), `stage.go` (etapa del pipeline) y sus pruebas.
- `internal/ingest/ingesttest/`: repos git temporales deterministas (`NewRepo`, `Isolate`, `State`, `Tree`).
- `internal/cli/`: `generate.go` (comando), `generator.go` (`LocalGenerator`), `sources.go`
  (`WorkspaceStatus`, `WorkspaceCost`), pruebas U e I; `clitest.GeneratorStub`.
- `cmd/bunji/main.go`: cableado (ingest, generador, fuentes de status y cost, logger enmascarado, TTY).
- `i18n/es.yaml`, `i18n/en.yaml`: claves nuevas `cli.flag.path|ref`, `cli.error.*`, `cli.config.*`,
  `cli.generate.*`.

## API exportada

- `Ingestor` (`Identify`, `Materialize(ctx, Source, dst)`); `GitIngestor`, `New(Options{ToolVersion, GitBinary})`.
- `Source{Path, Ref, ConfigHash}`; `Identity` (clave, repo, modo, ref, SHA, versión, hashes,
  `Reproducible`), `IdentityFormatVersion`; `Mode` (`ModeCommit`, `ModeWorkingTree`).
- `Key(KeyParts) string`, `NormalizeRepoID(root)`, `Excluded(path)`.
- `NewStage(ing, src, want)`: etapa `ingest` con salidas `src/` y `source.json`; `SourceArtifact()`,
  `IdentityArtifact()`, `StageName`, `SourceDirName`, `IdentityFileName`.
- Errores: `ErrInvalidSource`, `ErrNotGitRepo`, `ErrUnknownRef`, `ErrGit`, `ErrChanged`, `ErrDestination`.
- `cli`: `Generator`, `GenerateRequest`, `GenerateResult`, `NewGenerator(GeneratorDeps)`,
  `LocalGenerator`, `WorkspaceStatus`, `WorkspaceCost`; `Deps.Generator`, `Deps.Interactive`.

## Integraciones

- `config` → clave: `Config.Hash()` entra en `Source.ConfigHash`.
- `pipeline`: la clave se calcula antes (nombra el espacio de trabajo `<cache>/bunji/<clave>`); la
  etapa materializa y falla con `ErrChanged` si la clave ya no coincide. Reanudar con la misma clave
  salta la etapa.
- `telemetry`: logs de etapa con `telemetry.NewLogger` (enmascarado); `cost` agrega `usage.jsonl` de
  todos los espacios de trabajo; `status` muestra el `run.json` más reciente.

## Decisiones

- Modo commit con `git archive <sha>` en lugar de `git worktree add --detach`: worktree escribe en
  `.git/worktrees` del repo del dev y violaría CA-ING-01.1. La extracción filtra `.env*` en el flujo
  tar, sin tocar disco.
- Todo git corre con `--no-optional-locks` y `GIT_OPTIONAL_LOCKS=0` (status no refresca el índice) y
  `GIT_TERMINAL_PROMPT=0`.
- Escrituras solo con `os.Root` abierto en el destino (vacío o ausente); entradas no locales se rechazan.
- La ruta debe ser la raíz del repo: una subcarpeta se rechaza para no copiar un repo padre por
  accidente (por ejemplo, dotfiles en el home).
- Identidad del repo local: `file://` + ruta absoluta con enlaces resueltos.
- Clave: SHA-256 de componentes con prefijo de longitud y versión de formato (64 hex). Estado
  actual: hash de rutas cambiadas (`git status --porcelain -z --untracked-files=all --no-renames`) y
  su contenido; sin cambios la clave es la del commit y es reproducible. Cambios solo en archivos
  `.env*` excluidos no cuentan.
- Exclusión de `.env`/`.env.*` (salvo `.env.example`) en cualquier componente de la ruta, también
  carpetas `.env/` (virtualenv).
- `generate` sin `Generator` inyectado sigue siendo un stub (mantiene las pruebas de HU-CLI-05/06
  sin modificarlas); `main` inyecta el real.
- Progreso en stderr solo si es TTY; `status` elige el `run.json` con inicio más reciente.
- HU-ING-04: la copia se extrae en un directorio temporal (`Scratch`, bajo `<cache>/bunji-scratch`, con
  archivo `.owner` con el PID) y se mueve a destino con rename (copia si cruza sistemas de archivos). Se
  borra siempre al terminar; `generate` barre al inicio los directorios cuyo PID ya no existe.
- Límite de tamaño `limits.max_repo_mb` (500 por defecto), medido antes de copiar (`git ls-tree -r -l` o
  tamaños del árbol de trabajo). Excederlo da `ingest.ErrTooLarge` (`*SizeError`) y un mensaje con ambos
  tamaños. `Limits` no entra en el hash de configuración: no cambia lo que produce el análisis.
- HU-ING-02: un commit con `.gitmodules` o `filter=lfs` en algún `.gitattributes` no usa `git archive`: se
  clona con `--no-checkout --shared` en el scratch (el repo del dev no se toca), se hace `checkout --detach`,
  `submodule update --init --recursive` (con `protocol.file.allow=always` solo en ese comando, necesario para
  submódulos locales) y se verifica con `submodule status`. Para LFS se comprueba `git lfs version` antes de
  clonar (`ErrLFSMissing`, el mensaje nombra Git LFS) y en el clon se ejecuta `lfs install --local
  --skip-smudge` + `lfs pull`. Luego se copia el árbol sin `.git` ni `.env*`. En estado actual se copian los
  submódulos inicializados con las mismas reglas. Un fallo no deja el destino que la ingesta creó.
- HU-CLI-02 (`remote.go`, `giterrors.go`): `Source.URL` (exige `Ref`, excluye `Path`). `git ls-remote` resuelve
  rama/tag (el tag anotado, a su commit) sin descargar; un SHA de 40 hex se usa tal cual. La descarga va al
  scratch: `git init`, `remote add`, `fetch --depth 1 origin <sha>` y, si el servidor no lo permite, `fetch`
  completo; luego se verifica el SHA y se copia con la misma ruta de commit local (`archive`, o checkout si hay
  submódulos/LFS, con `origin` apuntando al remoto real). Sin credenciales propias: git usa su helper o SSH
  (`GIT_TERMINAL_PROMPT=0`, `GIT_SSH_COMMAND=ssh -o BatchMode=yes` si no estaba definido). La identidad usa
  `NormalizeRepoURL` (sin usuario ni contraseña, sin `.git` ni `/` final) y todo mensaje de error pasa por
  `redact`. Errores: `ErrAuth`, `ErrNetwork`, `ErrRefNotFound` (nombra la referencia) según el stderr de git.
- `ingesttest.GitServer`: servidor HTTP local con `git http-backend` y autenticación básica opcional (F-PRV).
- Con `--url` el `config.yml` no se lee (el repo remoto no se descarga antes de la identidad): se usan los
  valores por defecto. Pendiente si hace falta leer el `.bunji/config.yml` del commit remoto.

## Problemas

- `git archive` respeta `export-ignore` de `.gitattributes`: esos archivos no llegan a la copia en
  modo commit. Pendiente si un proyecto lo usa.
- F-LAR no existe aún como fixture: las pruebas usan repos sintéticos en `t.TempDir()`.
