Write, by reading source code only, an exact inventory of a web system as its users see it. It will be used as the correct answer of an exam, so be complete and never guess. Trace routes, controllers, templates/components, partials, models and validation to be sure.

Output ONE JSON file:
{"project":"<name>","framework":"<name>","ui":"web",
 "pages":[{"route":"/items/{id}/edit","auth":"public|login|role:<name>","source":"path:line"}],
 "forms":[{"route":"/items/{id}/edit","fields":[{"name":"title","type":"text","required":true,"rules":["maxLength(100)","unique"]}]}],
 "notes":"doubts, one line each"}

Pages: every GET address whose answer is an HTML screen that a person opens. Not: JSON or XML, downloads, files, redirects, partial HTML (such as Turbo frames/streams), POST/PUT/DELETE handlers, health checks. If two addresses show the same screen, list both. auth is what the server demands: login if any session is enough, role:<name> if a role or being the owner is needed; "public" includes pages meant only for visitors.
Write path parameters as {name}. No trailing slash, no query string, no locale prefix unless it is mandatory.

Forms: route is the page where the fields are SEEN, one entry for each page (repeat the entry if the same form appears in several pages, search boxes and shared headers included). Fields: every input, select, textarea, checkbox, radio or file that the user can fill. Not hidden inputs or buttons. name is the name attribute, or the bound state/property name when there is none.
required: true if an empty value is refused by the browser (required attribute) or by the server or model; for a checkbox only if it must be checked.
rules: what browser, server or model enforce, only with these words: maxLength(n) minLength(n) min(n) max(n) email url unique pattern(regex) equalTo(field) in(a,b) exists accept(ext,ext) maxSize(nKB) image. email also when type="email". in() when the server or the select fixes the values. Do not write "required" as a rule. Use maxLength only for an explicit limit in validation or in the attribute, not for database columns.

Read only inside the project folder you were given; no web, no subagents, do not run the project. Read economically: routes first, then only the files that matter. Before finishing, check your list against the routes file once more.
