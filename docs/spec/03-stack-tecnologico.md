# Stack tecnológico

Todas las piezas están decididas y verificadas; solo MySQL depende del resultado de un prototipo. Agregar o cambiar una dependencia requiere aprobación y registro aquí.

| Componente | Tecnología | Estado |
| --- | --- | --- |
| Lenguaje | Go | Decidido (ADR-001) |
| CLI | Cobra | Decidido |
| Construcción de imágenes | Railpack (MIT), invocado como CLI en versión fija | Decidido |
| Contenedores | Cliente oficial `github.com/moby/moby/client` (`github.com/docker/docker` está obsoleto desde Docker v29) | Decidido |
| Detección de stack | Reglas portadas de specfy/stack-analyser (MIT) | Decidido |
| Análisis estático | tree-sitter con los bindings oficiales `tree-sitter/go-tree-sitter` (cgo) | Decidido |
| Navegador | Chromium sin interfaz, controlado con chromedp y cdproto | Decidido (ADR-006) |
| Resaltado en la réplica | Driver.js (MIT) | Decidido (ADR-009) |
| Bases del sandbox | PostgreSQL con `CREATE DATABASE ... TEMPLATE`; SQLite por copia de archivo | Decidido; MySQL y MariaDB por volcado lógico (ADR-028) |
| Datos sintéticos | Generador propio con gofakeit (MIT) | Decidido (RP-05) |
| Esquema del modelo | JSON canónico validado con santhosh-tekuri/jsonschema v6 (draft 2020-12) | Decidido (RP-07) |
| Proxy de salida | goproxy (BSD-3) en modo transparente con MITM | Decidido (RP-04) |
| DNS del sandbox | Servidor propio con miekg/dns v1 (BSD-3) | Decidido (RP-04) |
| Correo | Mailpit (MIT) | Decidido (RP-04) |
| OAuth y OIDC | navikt/mock-oauth2-server (MIT) | Decidido (RP-04) |
| Almacenamiento S3 | adobe/S3Mock (Apache 2.0) | Decidido (RP-04) |
| Clientes LLM | SDK oficiales: `anthropic-sdk-go` y `openai-go` (este último marcado beta), con URL base configurable para proveedores compatibles | Decidido (ADR-010) |
| Logs | `log/slog` de la biblioteca estándar, salida JSON | Decidido |
| Pruebas | `go test` con testify para aserciones y testcontainers-go para contenedores en pruebas I y A | Decidido |
| Proxy del socket de Docker | wollomatic/socket-proxy (lista blanca por regex, restricción de montajes, imágenes firmadas) | Decidido (ADR-025) |
| Runtime de contenedores en la réplica | runc endurecido por defecto; gVisor (runsc) opcional | Decidido (ADR-026) |
| YAML | go.yaml.in/yaml/v3 (gopkg.in/yaml.v3 está archivado desde abril de 2025) | Decidido |
| Estado del servidor de réplica | SQLite con modernc.org/sqlite (Go puro, sin cgo) | Decidido |
| Router HTTP | net/http de la biblioteca estándar (rutas por método desde Go 1.22) | Decidido |
| Límite de tasa | `golang.org/x/time/rate` (HU-REP-10) | Decidido (D-02) |
| Compilación del widget | `github.com/evanw/esbuild` (`pkg/api`), invocado desde `go generate` | Decidido (ADR-019, D-02) |
| Markdown en el widget | markdown-it con HTML desactivado más DOMPurify | Decidido |
