# Widget del agente (`web/widget`)

Widget en TypeScript con Preact, Driver.js, markdown-it y DOMPurify, compilado con la API de esbuild
para Go desde `go generate ./web/widget/...` y embebido en el servidor de réplica (ADR-019, D-02).
Lo usan HU-REP-07, HU-REP-08, HU-AGE-01, HU-AGE-03 y HU-AGE-10; sus pruebas están en
`internal/replica` (A de punta a punta, ver `replica.md` y `agent.md`).

## Pruebas

- A en `TestReplicaFDemo` (Chromium local y en contenedor): banner y widget en 5 pantallas, aviso de
  pantalla, aviso de integración, mismos errores de consola con y sin widget, minimizado persistente,
  guía con Driver.js, elemento no encontrado sin resaltado, selección de un campo, respuestas
  saneadas. Todas pasan.
- Mutación verificada: con markdown-it `html: true` y sin DOMPurify falla T-AGE-10.1.
- Reproducible: `npm ci` + `go generate ./web/widget/...` dos veces da los mismos bytes; CI lo
  verifica con `git diff --exit-code -- internal/replica/assets`.

## Archivos

- `package.json` y `package-lock.json` (versiones fijas publicadas antes del 2026-10-18: preact
  10.29.8, driver.js 1.10.1, markdown-it 15.0.3, dompurify 3.4.17; dependencias transitivas con
  `npm install --before=2026-10-17`), `.gitignore` (`node_modules/`).
- `generate.go` (`//go:generate go run ./build`) y `build/main.go` (esbuild: IIFE, ES2020, JSX
  automático de Preact, minificado, cabecera «Code generated … DO NOT EDIT.»).
- `src/`: `main.tsx` (monta en un shadow root abierto), `App.tsx` (banner, avisos, panel, preguntas,
  pasos), `api.ts` (POST y lectura de SSE), `config.ts` (configuración inyectada y `fmt`),
  `markdown.ts` (markdown-it sin HTML + DOMPurify), `locate.ts` (localizadores del modelo: rol y
  nombre accesible, etiqueta, CSS; descripción de la selección), `guide.ts` (Driver.js y guía en
  `sessionStorage`), `watch.ts` (uso de integraciones), `storage.ts`, `widget.css` (incluye el CSS
  de Driver.js).
- Salida: `internal/replica/assets/widget.js` y `widget.css`, versionados para compilar sin Node.

## Decisiones

- Shadow root abierto con su propio `<link>` al CSS: los estilos de la app y del widget no se mezclan;
  el CSS también se enlaza en la página para el globo de Driver.js (clases con prefijo `ctd-`).
- Banner abajo a la izquierda y panel abajo a la derecha, para no tapar la navegación de la app.
- Guía: un paso a la vez; el paso avanza cuando el cliente actúa sobre el elemento resaltado y sigue
  en la página siguiente desde `sessionStorage`. Si el elemento no está, se dice y no se resalta nada.
- Minimizado en `localStorage`; todos los accesos al almacenamiento toleran que no exista.
- El texto de la pregunta se lee del campo al enviar (no del estado), y el host marca `data-ready`
  cuando el widget terminó de montar.
- Sin comprobación de tipos con `tsc` (TypeScript no está en el stack); esbuild solo transpila.

## Problemas

- Ninguno abierto.
