# Bloqueos

Cada bloqueo lleva ID (`BL-NNN`), historia afectada, descripción, análisis, opciones posibles y qué se
hizo mientras tanto.

## BL-001 — Laravel (pingcrm) no se puede construir en la sesión en la nube

- **Historia afectada:** H0 (P1), proyecto `inertiajs/pingcrm`; app de demo elegida en D-10.
- **Descripción:** `composer install` descarga los paquetes como zip desde la API de GitHub
  (`api.github.com`, `codeload.github.com`), y el proxy de salida de esta sesión responde 403 para
  repositorios que no están conectados a la sesión.
- **Análisis:** no es un fallo de la cascada ni del proyecto. Con `--prefer-source` Composer clona cada
  paquete con git (que sí funciona), pero el historial completo de unos 120 paquetes llenó el disco de la
  sesión (unos 20 GB) y se abandonó. Probar espejos de Packagist fue bloqueado por los permisos de la
  sesión, porque equivale a rodear la restricción de GitHub.
- **Opciones:** (1) correr pingcrm en la máquina del dev o en un entorno con acceso normal a GitHub;
  (2) que el dev amplíe el acceso de red del entorno; (3) usar como demo un proyecto cuyas dependencias
  vengan de registros accesibles (npm, Maven Central, PyPI).
- **Mientras tanto:** se revirtió el ajuste de Composer en `spikes/p1`; se sigue con los proyectos que usan
  npm y Maven.
