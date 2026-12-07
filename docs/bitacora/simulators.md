# Módulo simulators

## HU-SIM-01 — Proxy saliente, DNS y autoridad propia

Estado: hecha en lo que no necesita Docker (T-SIM-01.1 a .4 con U sobre loopback). Falta el cableado a la etapa
`simulators` y a `execution` (dns, red interna, montaje de la CA), que llega con HU-CLI-01 y HU-EJE-09.

### Paquetes y archivos
- `internal/simulators` (`simulators.go`): `Manager` (`New`, `Start`, `Log`, `ProxyAddrs`, `Stop`), `Options`, `Network`.
- `internal/simulators/ca`: `Authority` (`Generate`, `Load`, `Leaf`, `CertPEM`, `Pool`, `TLSCertificate`), permisos 0600
  y directorio 0700; `trust.go` con `TrustFor(language)` (variables, archivos y comando previo por lenguaje).
- `internal/simulators/catalog`: `Load(fs.FS)`, `ForHost`, `Match`, `Respond`; rechaza campos desconocidos y hosts repetidos.
- `internal/simulators/dns`: servidor `miekg/dns`; nombres internos al upstream (Docker 127.0.0.11), externos al proxy.
- `internal/simulators/proxy`: HTTP y HTTPS; certificado por SNI firmado por la CA; 502 JSON sin simulador; `Log`.
- `simulators/*.yaml` (catálogo embebido: `payments`, `maps`) y `schemas/simulator.schema.json`.

### Pruebas
| ID | Tipo | Resultado |
|---|---|---|
| T-SIM-01.1 | U | pasa: un host externo resuelve a la IP del proxy; un nombre interno sin upstream da NXDOMAIN |
| T-SIM-01.2 | U | pasa: un cliente que confía en la CA recibe la respuesta del simulador por HTTPS; sin la CA falla |
| T-SIM-01.3 | U | pasa: host sin simulador → 502 JSON `bunji-simulators` y entrada `sin simulador` en `log.jsonl` |
| T-SIM-01.4 | U | pasa: `ca.pem` y `ca.key` en `<workspace>/ca` con 0600; nada se instala en el host |

Las I con contenedores reales (F-EXT) quedan escritas para la máquina del dev cuando exista la etapa.

### Decisiones dentro del margen
- **No se usa goproxy.** El modo transparente (DNS que redirige + SNI/Host) se resuelve con `crypto/tls` y
  `net/http`; goproxy solo aporta MITM por CONNECT, que aquí no se usa. Se evita una dependencia. `go mod tidy`
  la retiró de `go.mod`; `miekg/dns` pasa a directa. También salió `gofakeit` (aún sin uso; HU-DAT-03 la vuelve a pedir).
- Catálogo mínimo declarativo (id, versión, hosts, rutas estáticas); el motor de respuestas llega con HU-SIM-05.
- La hora del registro va en un campo aparte (`time`) y sale del reloj inyectado.

### Pendiente
Etapa `simulators` antes de `execution`; `dns:` y red interna en la receta; montar la CA según `TrustFor`; instalarla
en el navegador de exploración; fixture F-EXT.
