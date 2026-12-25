# Registro de errores

Cada error encontrado al evaluar Bunji se anota aquí **en cuanto se ve**, antes de corregirlo. Sirve para no perderlo
entre sesiones y para resolver la clase de problema, no el caso.

**Cómo se usa**

1. Al ver un error: añade una fila en «Abiertos» con el proyecto, lo que se vio y su evidencia.
2. Antes de tocar código, completa **qué suponía Bunji** y **a qué otros proyectos afecta**. Si la solución solo sirve para
   ese proyecto, todavía no se ha entendido la causa.
3. La solución lleva una prueba que falla sin ella y un caso contrario que debe seguir igual.
4. Al subirla, pasa la fila a «Resueltos» con su commit. «Confirmado» significa visto en una corrida real, no solo en pruebas.

Las lecciones generales están en `metodo-de-evaluacion.md`, las cifras en `corrida-proyectos-reales.md` y lo que decide el
dueño en `bloqueos.md`.

## Abiertos

| ID | Visto en | Qué pasa | Clase de problema | Solución prevista |
| --- | --- | --- | --- | --- |
| E-04 | proyectos con su propio compose | el paquete para el cliente no lleva sus datos | el empaquetado solo conoce la base del sandbox | usar la misma base que ya reconoce `internal/seed/database.go` |
| E-61 | `ordering`, `inventory-management-system` | en una página con una contraseña no se prueba ningún formulario, ni los del perfil | la protección de la sesión es de toda la página, no del formulario que la pone en riesgo | probar los formularios sin contraseña que no cambien la cuenta del usuario de prueba |
| E-07 | `Django-WebApp` | `/search` sigue con error | por analizar | por analizar |

## Resueltos

| ID | Visto en | Qué suponía Bunji | Solución general | Commit | Confirmado |
| --- | --- | --- | --- | --- | --- |
| E-70 | `ecommerce-ssr-express`; Express con MongoDB sin usuarios de ejemplo | los usuarios de prueba se guardan en una tabla; en MongoDB no se creaban y nadie podía entrar | los primeros documentos del modelo de usuarios son los de prueba, con su rol, su cuenta activa y la clave cifrada por la propia aplicación; en SQL, el estado de la cuenta también queda abierto | ver «HU-DAT-04: test users in MongoDB…» | no |
| E-06 | `incubator`, `Unify_Store` | todo enlace del sistema lleva a una página; las fotos e informes se contaban como páginas, y con error | la dirección de un archivo no es una ruta | ver «HU-EXP-01: a link to a file…» | no |
| E-69 | `mood_opus`; todo proyecto con `packageManager` y un Node anterior a 22.22 | la última versión de una herramienta funciona con cualquier Node; `corepack` dejó de hacerlo con Node 20 | instalar el `corepack` que admite el Node del propio plan | ver «HU-EJE-02: the Corepack of its own Node…» | no |
| E-68 | `Unify_Store` | la base dice todas sus reglas; que hay una lista de deseos por usuario solo lo decía el código, y con cinco fallaba la portada | leer del código qué tablas tienen una fila por usuario (Django, Laravel, Rails), y repartir las filas por turnos entre sus padres | ver «HU-DAT-03: one row for each user…» | no |
| E-67 | `Unify_Store` (Django con `django-auto-logout`); cualquier aplicación que cierra la sesión por falta de uso | la sesión solo termina si la página acaba en la entrada; mientras un rol trabaja, la del otro caduca y sus páginas parecían prohibidas | comprobar la sesión de un rol que lleva un minuto sin usarse, y antes de creer un rechazo | ver «HU-EXP-01: a session that ends without use…» | no |
| E-66 | `DigiTechHealth` (`runtime.txt` con Python 3.11.9) | la versión exacta que nombra el proyecto siempre se puede instalar; aquí la red de la sesión no deja verificar su origen | otra entrega de la misma versión menor, que solo corrige fallos; la verificación nunca se apaga | ver «HU-EJE-02: another release of the version…» | no |
| E-65 | `valoria-parfume-ecommerce`; Laravel sin su `/home` | entrar bien es llegar a una página que funciona; un 404 después de entrar contaba como clave incorrecta | la prueba es volver a la página de entrada: si no pide la clave, la sesión está abierta | ver «HU-EXP-01: a login is judged by its own page…» | no |
| E-64 | `cptyres-system` | la respuesta que se ve es la de la dirección pedida; un 403 de otra página, a la que el servidor mandó al usuario, contaba como rechazo de la primera | si la dirección cambió, la respuesta es de la otra página | ver «HU-EXP-01: the answer of another page…» | no |
| E-63 | `cptyres-system` (MySQL con `YEAR`) | todo tipo de columna que no es número, fecha o texto admite una palabra; la base rechazaba la tabla entera y se perdían sus páginas | un generador para cada tipo con forma propia: año, hora, intervalo, dirección de red, punto, rango, dinero | ver «HU-DAT-03: columns whose type has a form of its own» | no |
| E-62 | `ordering`; paneles que crean y editan en una ventana | los formularios están en su propia página | probar también los que aparecen al pulsar un botón, abriendo la ventana antes de cada envío; se salta el que pueda cambiar la contraseña de quien lo usa | ver «HU-EXP-03: the forms that open in a window…» | no |
| E-58 | `super-blog`; cualquier interfaz que envía JSON | los errores de un formulario son los que la página dibuja | leer los errores de validación de la respuesta (Laravel, Rails, Django REST, express-validator, zod, JSON:API) y unirlos a su campo; si el servidor exige uno sin control visible, también es un campo | ver «HU-EXP-03: the errors that the server answers…» | no |
| E-60 | `ordering`; paneles con tablas que ordenan y filtran | todo botón fuera de un formulario puede ser el que lo envía, y merece cuatro o cinco envíos; así se iban los 20 minutos | si el primer envío no pide nada al servidor ni muestra un mensaje, solo se prueba una vez más, con valores válidos | ver «HU-EXP-07: a button that sends nothing…» | no |
| E-59 | `super-blog`; formularios que se abren con un enlace del correo | cualquier rechazo al escribir el correo de otro usuario prueba que no puede repetirse; «el token no es válido» creaba una regla falsa | si el mensaje habla del enlace o del código, o nombra otra regla, no prueba esa | ver «HU-EXP-03: a message about something else…» | no |
| E-57 | `ordering` (Vue); interfaces de React, Vue y Angular sin `name` | el texto de la etiqueta es el nombre del campo: `first_name` cuando el código dice `firstName`, y sus reglas no se unían | leer el nombre real en la petición que envía el formulario, junto al valor que Bunji escribió; si dos campos llevan el mismo valor y sus nombres no los distinguen, no se adivina | ver «HU-EXP-03: the names that the requests give…» | sí: `rails-base-app`, `pingcrm` |
| E-56 | `rails-base-app` (Vue); cualquier HTML con etiquetas mal enlazadas | una etiqueta está enlazada a su campo; si no, el campo no tenía nombre y se perdía | la etiqueta suelta es del único campo que tiene alrededor, y su `for` es el nombre; con varios campos no se adivina | ver «HU-EXP-03: a label that nothing joins…» | sí: `rails-base-app` |
| E-55 | `SafeZone` | si el servidor falla (500) al enviar la clave, la clave es incorrecta; el administrador perdía todas sus páginas | un fallo del servidor no es un rechazo: se vuelve a enviar una vez | ver «HU-EXP-01: a server that fails at the login…» | no |
| E-54 | `rails-base-app`, `webauthn-with-devise`; Rails sin datos de ejemplo | si el proyecto no trae usuarios, su código dice cómo cifra la clave, pero Bunji no miraba el de Ruby | cifrar con la propia aplicación: Devise (con su `pepper`) o `has_secure_password`; la columna puede llamarse `password_digest` | ver «HU-DAT-04: users of a Rails application…» | sí: `rails-base-app`, `webauthn-with-devise` |
| E-53 | `SafeZone` y `ordering`; Laravel Breeze y cualquier registro con confirmación | los usuarios de prueba ven todas las páginas; al dejarlos confirmados (E-37 en adelante) nadie veía `/verify-email` | abrir, con la cuenta que crea el registro del visitante, las páginas que mandaron a todos los demás a otro sitio; se guardan sin atribuirlas a ningún rol | ver «HU-EXP-01: the pages of a new account» | sí: `SafeZone` |
| E-26 | `FitPlan` | los programas del proyecto están en el PATH | si no se encuentra, probar con las carpetas de programas del proyecto (`bin`, `node_modules/.bin`, `vendor/bin`) | ver «HU-DAT-02: a seed command may name…» | no |
| E-49 | `PhoneCareHub` (PostgreSQL con listas) | toda columna guarda un valor suelto | una columna de lista recibe la lista vacía; antes la base rechazaba la tabla entera | ver «HU-DAT-03: keys of text that an application makes up…» | no |
| E-51 | `PhoneCareHub` (Next.js con `next-auth`) | cada ruta declara quién puede entrar | leer del `middleware` de `next-auth` las direcciones que protege; uno escrito a mano no se interpreta | ver «HU-ANA-03, HU-ANA-04: schemas of yup, zod and Joi…» | sí, en `PhoneCareHub` |
| E-52 | `PhoneCareHub`; listas de Material UI y Radix | un control que se dibuja está en el árbol de accesibilidad | el control escondido con `aria-hidden` que guarda el valor de la lista también es un campo | ver «HU-EXP-03: the control behind a list…» | con navegador real |
| E-50 | `PhoneCareHub`; aplicaciones de React y Next.js | las reglas están en el servidor o en la página | leer los esquemas de yup, zod y Joi, y seguir los `import` de cada página hasta los suyos. Pendiente: las aplicaciones de React sin Next.js, cuyas rutas no son archivos | ver «HU-ANA-03, HU-ANA-04: schemas of yup, zod and Joi…» | sí, en `PhoneCareHub` |
| E-48 | `PhoneCareHub`; proyectos con Prisma y `uuid()` o `cuid()` | una clave de texto es una palabra | si se llama `id`, es un identificador inventado por la aplicación. Con palabras, `/appointment/montaña` parecía una página propia | ver «HU-DAT-03: keys of text that an application makes up…» | no |
| E-47 | `invento`; paneles con Filament y otras bibliotecas de componentes | un campo tiene `name` | sin él, el nombre es el final de su `id` cuando es una ruta (`data.supplier_id`); un botón con papel de interruptor es un campo | ver «HU-EXP-03: controls named by their id…» | con navegador real |
| E-46 | `mini-digi`; cualquier página que salta a otra a los pocos instantes | la página no cambia mientras se lee; si cambiaba, Bunji creía muerto el navegador o guardaba la página vacía | comprobar que el documento es el mismo al empezar y al terminar; si no, esperar y leer de nuevo | ver «HU-EXP-01: a page that goes on to another one…» | con navegador real |
| E-45 | `PhoneCareHub` (`next-auth`) | una variable que nadie declara no hace falta | con `next-auth`, dar siempre `NEXTAUTH_URL` con la dirección del propio sistema, y leer también los archivos `.tsx` al buscar variables | ver «HU-EJE-06: the address that NextAuth needs…» | sí, en `PhoneCareHub` |
| E-44 | `FitPlan`; proyectos Rails con editor de texto (Trix) | un campo de texto es un control de HTML | el campo es la entrada oculta donde escribe el editor | ver «HU-EXP-01, HU-EXP-03: a record written as a format…» | con navegador real |
| E-43 | `FitPlan` | la clave de un registro es un tramo entero de la dirección | en Rails puede ir como formato (`/healthy_metric.3`): es la misma página | ver «HU-EXP-01, HU-EXP-03: a record written as a format…» | no |
| E-42 | `cbt-flask` | cada fila puede tener su propio usuario | si la columna es única y admite vacío, las filas que sobran van sin él | ver «HU-EXP-04, HU-DAT-03: a link that deletes in any language…» | sí, en `cbt-flask` |
| E-41 | `cbt-flask`; cualquier MySQL con `CHECK (x IN (…))` de textos | MySQL escribe las reglas como PostgreSQL | quitar las comillas escapadas antes de leer los valores; la tabla entera quedaba vacía | ver «HU-EXP-04, HU-DAT-03: a link that deletes in any language…» | sí, en `cbt-flask` |
| E-40 | `cbt-flask` (en indonesio): Bunji borró al profesor y al alumno antes de que entraran | los enlaces de borrar se reconocen por palabras en español o inglés | un enlace que pide confirmación es de borrado en cualquier idioma, y palabras de ocho idiomas más | ver «HU-EXP-04, HU-DAT-03: a link that deletes in any language…» | sí, en `cbt-flask` |
| E-39 | `Django-eCommerce-Website` (login con error 500) | lo que el autor crea a mano en su base tras instalar no hace falta | con `django-allauth`, crear la aplicación de cada proveedor que no la tenga, con credenciales ficticias | ver «HU-DAT-04: accounts that can sign in…» | sí, en `Django-eCommerce-Website` |
| E-38 | `Django-eCommerce-Website`, `rails-base-app`, `webauthn-with-devise` (era E-05) | un usuario con contraseña ya puede entrar | dejar las cuentas de prueba confirmadas, activas y desbloqueadas, en su fila y en las tablas que la acompañan (perfil, correos) | ver «HU-DAT-04: accounts that can sign in…» | sí, en `Django-eCommerce-Website` |
| E-37 | `Django-eCommerce-Website` (`django-allauth`) | las reglas de las contraseñas solo están en los formularios de Django | los de `allauth`, la biblioteca de registro más usada, siguen los mismos validadores y también repiten la contraseña | ver «HU-ANA-02: the passwords of django-allauth…» | sí, en `Django-eCommerce-Website` |
| E-36 | `online-voting-system` (administrador rechazado con 403) | el rol de un usuario está en un solo sitio | al administrador creado con la orden del framework se le pone también la columna que lo dice (`is_admin`) | ver «HU-EXP-01, HU-EXP-04: read the elements…» | sí, en `online-voting-system` |
| E-35 | todos; visto en `invento`, `inventory-management-system` y `ordering` (era E-03) | leer cada elemento de la página por separado cuesta poco | leer 16 a la vez: con el navegador en su contenedor, una página de 150 elementos pasa de 7,7 a 0,75 s. Era la causa de agotar los 20 minutos | ver «HU-EXP-01, HU-EXP-04: read the elements…» | sí, en `invento` y `cbt-flask` |
| E-34 | `cbt-flask`: Bunji colgado 16 minutos | nada retiene las tablas al devolver los datos; la aplicación deja transacciones abiertas | si la restauración espera 3 s, cerrar solo las conexiones inactivas que la bloquean (MySQL y PostgreSQL) | ver «HU-EXP-01, HU-EXP-04: read the elements…» | sí, en la base bloqueada real y con pruebas de integración |
| E-27 | `FitPlan`: Bunji usó 13 GB y el sistema lo mató | toda tabla que espera a un ciclo de claves está dentro del ciclo; se elegía la misma sin fin | aplazar solo claves que de verdad cierran un ciclo, y cada una una sola vez. Afectaba a cualquier base con un ciclo y tablas que dependen de él | ver «HU-EXP-01, HU-DAT-03…: what the repetition of the sixth round showed» | sí, en `FitPlan` |
| E-28 | `PhoneCareHub` (Material UI + Formik) | un formulario tiene un botón de envío de HTML | en un formulario sin él, el último botón que no sea cancelar, mostrar, etc. es el que envía | ver «HU-EXP-01, HU-DAT-03…: what the repetition of the sixth round showed» | sí, en `PhoneCareHub` |
| E-29 | `PhoneCareHub` (Next.js) | las páginas se declaran en alguna línea del código | leer las páginas de la ruta de sus archivos (`app/` y `pages/`) | ver «HU-EXP-01, HU-DAT-03…: what the repetition of the sixth round showed» | sí, en `PhoneCareHub` |
| E-30 | `online-voting-system` (Laravel sin `.env.example`) | los archivos del proyecto nombran las variables que necesita; sin `APP_KEY`, todas las páginas dan 500 | todo Laravel recibe su clave y escribe sus errores en el registro del contenedor | ver «HU-EXP-01, HU-DAT-03…: what the repetition of the sixth round showed» | sí, en `online-voting-system` |
| E-31 | `mini-digi` | una lista de `pip freeze` es coherente consigo misma | si pip la rechaza por contradictoria y todo tiene versión fija, instalarla tal cual (`--no-deps`), como la tiene el autor | ver «HU-EXP-01, HU-DAT-03…: what the repetition of the sixth round showed» | sí, en `mini-digi` |
| E-32 | `courier` (Spring) | la tabla de usuarios se llama como tal; y en Java no se miraba cómo se guarda la contraseña | sin tabla con ese nombre, la que tiene correo y contraseña; reconocer en Java la contraseña sin cifrar. Con `BCryptPasswordEncoder` sigue sin poder crearse el usuario | ver «HU-EXP-01, HU-DAT-03…: what the repetition of the sixth round showed» | sí, en `courier` |
| E-33 | `courier` (MySQL con Hibernate) | un sí/no es `boolean` o `tinyint`; `bit` recibía una palabra y la tabla quedaba vacía | tratar `bit` como sí/no | ver «HU-EXP-01, HU-DAT-03…: what the repetition of the sixth round showed» | sí, en `courier` |
| E-25 | `FitPlan` (Rails 8) | una aplicación tiene una sola base de datos | dar su dirección a cada base que nombra `config/database.yml`. Rails 8 usa cuatro por defecto | ver «HU-EJE-06: each database of a Rails…» | sí, en `FitPlan` |
| E-22 | `PhoneCareHub` (Next.js 15) | compilar no necesita nada del sistema | si falla al generar páginas, compilar sin ellas y generarlas al pedirlas. Pendiente: en ese modo las variables `NEXT_PUBLIC_` pueden quedar vacías en el navegador | ver «HU-ING-01, HU-EJE-02: configurations…» | sí, en `PhoneCareHub` |
| E-24 | `java-springboot-courier-management-system` | la configuración está en el repositorio con su nombre | copiar en la copia aislada la que solo trae como ejemplo (`application-example.properties`, `config.sample.php`…) | ver «HU-ING-01, HU-EJE-02: configurations…» | sí, en `courier` |
| E-23 | `Django-eCommerce-Website` (perdió toda la exploración) | si muere el navegador hay que empezar de nuevo | otro navegador sigue donde iba, y solo se pierde la página que lo mató. Falta saber por qué muere | ver «HU-EXP-01: a page that ends the browser…» | no |
| E-21 | `invento` (21 de 42 páginas sin abrir) | conviene pulsar los botones de una página en cuanto se ve | gastar el tiempo de lo que más dice a lo que menos: páginas, después botones, después formularios | ver «HU-EXP-07: every page is seen before…» | no |
| E-20 | `Anime-WebSite` | las reglas están en el código o en la página | leer también lo que solo impide la base de datos (`UNIQUE`), con su evidencia | ver «HU-ANA-02, HU-ANA-03: the values that only the database…» | no |
| E-01 | `mini-digi` | la lista de dependencias sirve para cualquier sistema | dejar fuera los paquetes que solo existen para Windows o macOS, en Python y en Node | ver «HU-EJE-02: the packages of another system…» | no |
| E-02 | `cbt-flask` | un usuario es una sola fila | el perfil en otra tabla va al usuario de ese rol, y se crea si falta; sus otros dos roles, por E-10 | ver «HU-DAT-04: the record of a role…» | no |
| E-10 | `Fleure-Flower` | hay una sola página de entrada | probar las demás entradas del código antes de dar por malo a un usuario | ver «HU-EXP-01: a user refused…» | no |
| E-11 | `online-voting-system` | el cargador de datos del proyecto funciona | seguir con datos propios y avisar (D-24) | ver «HU-DAT-02: a broken seeder…» | no |
| E-12 | `incubator` | todos los servicios externos se pueden simular | Redis como servicio (D-23) | `2026-12-25` | sí: 5 → 80 % |
| E-13 | `ordering` | da igual el orden en que se gasta el tiempo | ver todas las páginas antes de enviar formularios | ver «HU-EXP-07: the pages of a visitor…» | no |
| E-14 | `inventory-management-system` | con el compose del proyecto ya está todo | llenar y restaurar la base que esté en marcha | ver «HU-DAT-03, HU-EXP-04, HU-EJE-01…» | sí: reglas 48 → 96 % |
| E-15 | `inventory-management-system` | las palabras cercanas son los valores de un campo | leer el tipo que el código declara, en cualquier columna | ver «HU-DAT-03, HU-ANA-03: a declared type…» | en parte: compras y ventas |
| E-16 | `hackathon-starter` | «menos de» habla siempre de un mínimo | distinguir una queja de una exigencia | ver «HU-EXP-03: a message that demands…» | no |
| E-17 | `incubator` | un nombre de campo por página es un solo campo | afirmar solo lo que vale en los dos formularios | ver «HU-ANA-03: a field that a page has…» | no |
| E-18 | `E-Shop-Using-PHP` | una redirección es un rechazo | juzgar una ruta por cómo se usa | ver «HU-DAT-03, HU-EXP-01…» | sí |
| E-19 | `voting-app-node` | las reglas de Express se escriben a mano | leer `express-validator` | ver «HU-ANA-03: read the rules…» | sí: reglas 29 → 64 % |

## Trampas de las herramientas

| Herramienta | Qué hace | Cómo se evita |
| --- | --- | --- |
| Railpack | quita las comillas de `RAILPACK_INSTALL_CMD`: `<`, `(` o `*` llegan sueltos al shell | sin caracteres especiales, o `unquoted` (`internal/execution/cascade/othersystem.go`). Visto dos veces |
| Caché de Go | si se vacía, la siguiente compilación tarda más de un minuto y parece un programa colgado | no borrar archivos recientes de `go-build` |

## Errores del propio método

| Visto | Qué pasó | Regla |
| --- | --- | --- |
| 2026-12-25 | tres corridas se perdieron por falta de disco y el comparador no lo mostraba | contar cuántos terminan, no solo comparar los que dieron cifra |
| 2026-12-25 | cinco errores 500 «desaparecieron» porque no había datos | comprobar por qué mejora una cifra antes de atribuirla a un arreglo |
| 2026-12-25 | una prueba nueva pasaba también sin el arreglo | ver fallar cada prueba sin el arreglo antes de subirla |
| 2026-12-25 | se editó código mientras corrían las comprobaciones previas a subir, y fallaron por eso | no tocar el árbol hasta que terminen |
| 2026-12-25 | una tanda entera se detuvo al matar uno de sus procesos | no matar procesos de una tanda en marcha |
