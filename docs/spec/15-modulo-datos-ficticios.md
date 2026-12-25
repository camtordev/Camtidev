# Módulo: Datos ficticios

**Responsabilidad:** crear el esquema real con datos ficticios, usuarios por rol y una base plantilla clonable por sesión. **Paso:** 6. **Depende de:** ejecución.

### Diseño de datos sintéticos (RP-05, aprobado)

**Orden de fuentes de datos:** seeders del proyecto; si no hay, sus factories; si tampoco hay, el generador propio.

**Generador propio (Go):**

1. Lee el esquema real de la base del sandbox después de las migraciones: tablas, tipos, `NOT NULL`, `unique`, `check` y llaves foráneas.
2. Arma el grafo de llaves foráneas y genera en orden topológico, de padres a hijos. Los ciclos se resuelven insertando primero con nulos y completando después.
3. Asigna un generador a cada columna por heurística de nombre y tipo, usando la librería gofakeit (MIT, sin dependencias, con semilla reproducible). Las columnas que la heurística no reconoce se mapean con el LLM barato una sola vez por esquema, y el mapeo se guarda en la receta.
4. Valida cada fila contra las restricciones y reintenta con otro valor si alguna falla.

**Parámetros:** 20 filas por tabla por defecto (configurable por tabla), semilla fija por proyecto e idioma de los textos según el idioma por defecto.

### Implementación

| HU | Paquete | Tecnología y enfoque |
| --- | --- | --- |
| HU-DAT-01 | `seed`, `adapters/` | Comando de migraciones declarado por el adaptador; la conexión siempre apunta a la base del sandbox |
| HU-DAT-02 | `seed` | Seeders y factories por comandos del adaptador o de `config.yml` |
| HU-DAT-03 | `seed`, `llm` | Introspección del esquema (`information_schema` o `sqlite_master`); orden topológico; gofakeit con semilla; mapeo de columnas sugerido por el LLM guardado en `recipe.yml` |
| HU-DAT-04 | `seed`, `adapters/` | Usuarios creados con el mecanismo del framework (comando o seeder del adaptador), para usar su propio hash de contraseñas |
| HU-DAT-05 | `seed`, `dbclone` | `Seeder.Clone` delega en `internal/dbclone`, compartido con el servidor de réplica (D-01). PostgreSQL: `CREATE DATABASE ... TEMPLATE` sobre una plantilla marcada como tal; SQLite: copia de archivo; MySQL y MariaDB: volcado con mysqldump (o mariadb-dump) usando --single-transaction --routines --triggers, restaurado en una base nueva del servidor compartido |

### HU-DAT-01 · Esquema real y aislamiento de datos (MVP)

Como dev, quiero que la base de la réplica tenga exactamente el esquema de mi proyecto y nunca mis datos reales, para que sea fiel y segura.

- **CA-DAT-01.1** Dado las migraciones del proyecto, cuando se preparan los datos, entonces se ejecutan sobre la base del sandbox y el esquema resultante es el del proyecto.
- **CA-DAT-01.2** Dado una migración que falla, cuando ocurre, entonces se reporta con el error y la etapa se detiene.
- **CA-DAT-01.3** Dado cualquier configuración del proyecto que apunte a una base externa, cuando se preparan los datos, entonces se ignora y solo se usa la base del sandbox.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-DAT-01.1 | 01.1 | I | F-LAR | Tablas y columnas de la base igual a las definidas por las migraciones |
| T-DAT-01.2 | 01.2 | I | F-LAR con una migración rota | Error reportado con el nombre de la migración |
| T-DAT-01.3 | 01.3 | I | `.env.example` apuntando a un host externo | 0 conexiones a ese host; base del sandbox con datos |

### HU-DAT-02 · Seeders y factories del proyecto (MVP)

Como dev, quiero que se usen mis seeders y factories, para que los datos sean los que yo ya preparé.

- **CA-DAT-02.1** Dado seeders en el proyecto, cuando se preparan los datos, entonces se ejecutan antes de cualquier generación sintética.
- **CA-DAT-02.2** Dado comandos de seed declarados en el archivo de configuración, cuando se preparan los datos, entonces se usan en lugar de los detectados.
- **CA-DAT-02.3** Dado un seeder que falla, cuando ocurre, entonces se reporta y se ofrece continuar con datos sintéticos.
  > **D-24 (2026-12-25), lectura de CA-DAT-02.3:** en una ejecución sin nadie que conteste, continuar es lo que se hace si
  > Bunji puede generar datos, y queda avisado en el registro, en `seed/report.json` y en los pendientes de revisión.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-DAT-02.1 | 02.1 | I | F-LAR | Los registros creados por sus seeders existen |
| T-DAT-02.2 | 02.2 | I | Configuración con un comando de seed propio | Se ejecuta ese comando y no el detectado |
| T-DAT-02.3 | 02.3 | I | F-LAR con un seeder roto | Error reportado; opción de continuar ofrecida |

### HU-DAT-03 · Datos sintéticos coherentes (MVP)

Como dev, quiero que si no tengo seeders se generen datos realistas, para que la réplica no se vea vacía ni con basura. *Diseño aprobado en RP-05.*

- **CA-DAT-03.1** Dado el esquema, cuando se generan datos, entonces se respetan tipos, `NOT NULL`, `unique`, `check` y llaves foráneas.
- **CA-DAT-03.2** Dado columnas con significado reconocible (correo, nombre, teléfono, monto, fecha), cuando se generan, entonces los valores tienen forma coherente.
- **CA-DAT-03.3** Dado una semilla, cuando se generan los datos dos veces, entonces el resultado es idéntico.
- **CA-DAT-03.4** Dado el idioma por defecto, cuando se generan textos, entonces están en ese idioma.
- **CA-DAT-03.5** Dado una cantidad por tabla configurada, cuando se generan, entonces se respeta.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-DAT-03.1 | 03.1 | I | F-NOS | 0 violaciones de restricciones; cada llave foránea apunta a una fila existente |
| T-DAT-03.2 | 03.2 | U | Columnas `email`, `name`, `amount` | Correos válidos, nombres no vacíos, montos no negativos |
| T-DAT-03.3 | 03.3 | U | Misma semilla dos veces | Volcados idénticos |
| T-DAT-03.4 | 03.4 | U | Idioma `en` | Textos generados en inglés |
| T-DAT-03.5 | 03.5 | I | 25 filas por tabla en F-NOS | 25 filas en cada tabla |

### HU-DAT-04 · Usuarios de prueba por rol (MVP)

Como dev, quiero un usuario de prueba por cada rol, para que la exploración y la réplica muestren lo que ve cada perfil.

- **CA-DAT-04.1** Dado roles declarados o detectados, cuando se preparan los datos, entonces existe un usuario por rol.
- **CA-DAT-04.2** Dado cada usuario, cuando se inicia sesión con sus credenciales por la interfaz real, entonces el acceso funciona.
- **CA-DAT-04.3** Dado credenciales declaradas por el dev, cuando existen, entonces se usan; si no, se generan y se registran en el espacio de trabajo.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-DAT-04.1 | 04.1 | I | F-LAR con 2 roles | 2 usuarios, uno por rol |
| T-DAT-04.2 | 04.2 | A | F-LAR y F-RS | Login exitoso por la interfaz con cada usuario |
| T-DAT-04.3 | 04.3 | I | Configuración con credenciales propias | Se usan esas credenciales |

### HU-DAT-05 · Base plantilla y clonación por sesión (MVP)

Como dev, quiero una base plantilla que se clone por sesión, para que cada cliente empiece igual sin afectar a otros. *Método para MySQL decidido en RP-13 (ADR-028).*

- **CA-DAT-05.1** Dado los datos preparados, cuando termina la etapa, entonces se crea una plantilla inmutable.
- **CA-DAT-05.2** Dado una sesión nueva, cuando se clona, entonces recibe una copia independiente.
- **CA-DAT-05.3** Dado PostgreSQL, cuando se clona, entonces se usa `CREATE DATABASE ... TEMPLATE`; dado SQLite, una copia del archivo; dado MySQL o MariaDB, un volcado lógico restaurado en una base nueva del mismo servidor.
- **CA-DAT-05.4** Dado cada clonación, cuando ocurre, entonces se registra su duración.

| Prueba | CA | Tipo | Preparación | Resultado esperado |
| --- | --- | --- | --- | --- |
| T-DAT-05.1 | 05.1 | I | F-LAR | Plantilla creada; un intento de escritura sobre ella se rechaza |
| T-DAT-05.2 | 05.2 | I | Dos clones; insertar una fila en uno | La fila no existe en el otro ni en la plantilla |
| T-DAT-05.3 | 05.3 | I | Un fixture PostgreSQL, uno SQLite y uno MySQL | Método correcto registrado en cada uno |
| T-DAT-05.4 | 05.4 | I | 10 clonaciones | 10 duraciones registradas |
