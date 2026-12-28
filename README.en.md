# Bunji

[Español](README.md)

Bunji takes the repository of a web application, runs it in containers with fictitious data and builds a browsable
replica of it, with an agent that guides the client inside the application. It is for showing a system to someone who
has no access to it (a client, a jury, a new team) without giving them the code or the real data. Bunji reads the code
and walks the running application with a browser to learn its screens, forms and validations.

**What it does not do:** it does not deploy the application for production, it does not migrate or keep real data, it
does not fix the code of the project and it does not promise that every project starts: when it cannot go on, it asks
or stops and says why.

> Status: beta. The numbers of which projects work without a model are in `docs/bitacora/corrida-proyectos-reales.md`.

## Requirements

- **Docker** with Compose v2 and Buildx, with the **containerd image store**. In `/etc/docker/daemon.json`:
  `{"features": {"containerd-snapshotter": true}}`, then restart Docker. With the classic store, Railpack fails.
- **Railpack 0.43.0** in the `PATH` (<https://railpack.com>).
- **git** and **Go 1.26** or later, to install from source.
- **Memory and disk:** it depends on the project. As a guide, not measured: 8 GB of RAM and 30 GB free; the images and
  the build cache grow with each project. Each container is limited by `limits.memory_mb`, `limits.cpus` and
  `limits.pids`.
- The browser of the exploration (Chromium) comes in a Docker image: there is nothing to install.

## Install from source

```sh
git clone https://github.com/camtordev/camtidev.git bunji
cd bunji
go build -o bin/ ./cmd/bunji ./cmd/bunji-replica
export PATH="$PWD/bin:$PATH"
bunji --help --lang en
```

`bunji-replica` is the server of the replica. `bunji package` puts it in an image `bunji-replica:<version>` the first
time, from the binary next to `bunji` or in the `PATH`. Add `--lang en` to any command for English messages.

## The whole walk with the demo project

`testdata/fixtures/f-demo` is a small CRM in Node with two roles. `bunji generate` needs the root of a git repository,
so copy it first:

```sh
cp -r testdata/fixtures/f-demo /tmp/f-demo && cd /tmp/f-demo
git init -q && git add -A && git commit -qm demo
```

Before going on, choose the model in `.bunji/config.yml` (see the next section) and set its key if it needs one.

1. **Generate** the replica, leaving the system running to package it afterwards:

   ```sh
   bunji generate --keep-running --lang en
   ```

   It prints a line per stage (`▶ stage…`, `✓ stage (… ms)` or `↷ stage (cached)`) and, at the end, the analysis and its
   commit, the working folder (`Workspace: …`), the brain (`Brain: …`) and how to stop the system
   (`docker compose -p … down`). With `--html` it also writes a page of the brain.

2. **Review** what the client will see:

   ```sh
   bunji review                 # lists what is pending
   bunji review --hide <id> --accept <id> --write
   ```

   It prints how many items are pending and how many are undecided. `--write` saves the decisions in
   `.bunji/review.yml`; `bunji generate` publishes them.

3. **Package** the system that was left running:

   ```sh
   bunji package --out /tmp/f-demo-package
   ```

   It ends saying that the package is ready and where. It warns when undecided items are left.

4. **Deploy** the package with Docker on this machine:

   ```sh
   bunji deploy /tmp/f-demo-package --dir /tmp/f-demo-deploy
   ```

   It ends with the deployed version and its port, 8080 (the port is in `deploy.yml` of that folder).
   `bunji deploy --rollback <version> --dir …` goes back to an earlier version.

`bunji status` shows the state of the last run and `bunji cost` the tokens spent and their cost.

## Configuration: `.bunji/config.yml`

The whole schema is in `schemas/config.schema.json`. A commented example:

```yaml
version: 1
language: en              # language of the replica and its agent: es or en

llm:
  # Choose ONE of the three variants. The model names are examples: check the current ones with your provider.

  # 1. Claude (Anthropic). The key goes in the variable ANTHROPIC_API_KEY, never in this file.
  provider: anthropic
  model: claude-sonnet-4-5          # strong model
  fast_model: claude-haiku-4-5      # cheap model for the short questions (optional)

  # 2. A provider compatible with OpenAI, as DeepSeek or GLM:
  # provider: openai
  # base_url: https://api.deepseek.com/v1     # GLM: https://open.bigmodel.cn/api/paas/v4
  # model: deepseek-chat                      # GLM: glm-4.6
  # api_key_env: DEEPSEEK_API_KEY             # variable with the key (OPENAI_API_KEY by default)

  # 3. A model of this machine with Ollama or llama.cpp: no key, and the code does not leave the machine.
  # provider: openai
  # base_url: http://localhost:11434/v1
  # model: qwen3:4b
  # timeout_seconds: 900    # limit of each request; 600 by default with a local server, 120 with another one
  # agent: auto             # auto (default): with a local model the free agent is not used, the model only
  #                         # chooses; always or never to decide it yourself

budget:
  run_tokens: 2000000       # tokens of the whole run; 0 is unlimited

roles:                      # test users with which Bunji signs in; fictitious passwords
  - name: admin
    users:
      - login: admin@f-demo.test
        password: demo-admin

# seed:
#   commands:               # your own commands to load the data (they replace the ones Bunji finds)
#     - php artisan db:seed

explore:
  max_states: 60            # screens and states at most
  timeout_minutes: 10       # time of the exploration

limits:
  memory_mb: 2048           # memory of each container
```

The other sections (`env`, `processes`, `exclude_paths`, `seed.rows_per_table`, `limits.max_repo_mb`) are described in
the schema.

## When it stops

- **Questions.** When Bunji does not know something (a variable without a value, how a component starts, which command
  loads the data, which user signs in), it asks in the terminal, with the error that led to the question. The answers
  stay in the recipe, under `answers`, and are not asked again. With nobody there (no terminal), it stops saying that
  an answer of the dev is required: add it to `.bunji/recipe.yml`, under `answers`, and run again. Passwords are never
  kept in the recipe: the question says in which environment variable to put them.
- **Logs.** Each run has its folder in the user cache (`~/.cache/bunji/<key>/` on Linux, `~/Library/Caches/bunji/<key>/`
  on macOS); the `Workspace:` line names it. The log of each stage is `logs/<stage>.log`, and `bunji status` names it.
- **Repeat.** `bunji generate` reuses what is done and runs again from the stage that changed. `--force` does it all
  again. A failure of the machine (full disk, network down, download limit) is reported as such: fix it and run again.

## Security

- **What runs:** the code of the project, its dependencies and its data commands, always inside Docker containers
  with limits of memory, processes and CPU and without privileges. Building needs to download dependencies. Bunji never
  writes in the repository unless you ask (`review --write`); it works on a copy.
- **Where:** on your machine, with your Docker. Nothing goes to another server except what is sent to the model.
- **What is sent to the model:** parts of the build and start logs, parts of the code that the agent asks to read, the
  fields of the forms, the names of the columns and the texts of the screens. Before sending them, Bunji masks what looks
  like a key or a token. The key of the model is only read from the environment variable that you configure. With a
  model of your machine (a local `base_url`), none of it leaves the machine.
- The passwords of `roles` are of fictitious users: do not put real credentials there.

## License

FSL-1.1-ALv2 (Functional Source License, becoming Apache 2.0 two years after each version), as ADR-003 in
`docs/spec/02-decisiones-de-arquitectura-adr.md` says. Free use, also commercial, except to compete with Bunji.
