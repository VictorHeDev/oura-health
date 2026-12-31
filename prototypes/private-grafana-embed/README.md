# Private Grafana embed prototype

[VIC-110](https://linear.app/victor-he-personal/issue/VIC-110/prototype-a-private-grafana-panel-embed) tests one synthetic sleep trend in a separate static page. NGINX serves the page and proxies Grafana on the same origin. Grafana's own session and dashboard permissions protect the chart; the page shell is visible before login. Anonymous access, public dashboards, and snapshots are disabled.

## Run locally

From the repository root, in a shell with Docker Compose and OpenSSL:

```sh
export VIC110_ADMIN_PASSWORD="$(openssl rand -hex 24)"
docker compose --env-file /dev/null -p oura-vic-110-iframe \
  -f prototypes/private-grafana-embed/compose.yaml up -d
```

1. Open <http://127.0.0.1:17410/health-preview.html>. Use `127.0.0.1` exactly; the proxy rejects other hosts.
2. Click **Sign in to Grafana**. Use `prototype-admin` and the generated `VIC110_ADMIN_PASSWORD` from your shell, then reload the preview. A Grafana account with the Viewer role also works.
3. Open the preview in a private browser window to see the signed-out state.

Only the proxy publishes a host port. The dashboard uses Grafana's built-in TestData source, with no database service or persistent volume. Grafana's local state is discarded on stop.

In the same shell, remove the prototype:

```sh
docker compose --env-file /dev/null -p oura-vic-110-iframe \
  -f prototypes/private-grafana-embed/compose.yaml down
unset VIC110_ADMIN_PASSWORD
```

## Verified

- With Grafana 13.4.1 and headless Chromium 145, a fresh browser context saw a login form in the frame and no chart. The embed URL redirected to `/login` (302), and the dashboard and query APIs returned 401.
- After a disposable Viewer logged in through the linked tab, reloading rendered the chart and its query returned all seven synthetic values. At 1280×800, 375×667, and 320×640, the chart fit the iframe and neither the page nor the iframe had horizontal overflow.
- Grafana's effective settings confirmed anonymous access, public dashboards, and snapshots were disabled. The proxy returned `frame-ancestors 'self'`, a frame on another local origin failed to load, and an unexpected `Host` received 421.

The phone-sized checks used emulated viewports. Physical phones, other browsers, HTTPS, and deployed authentication were outside this test.

References: [Grafana panel embedding](https://grafana.com/docs/grafana/latest/dashboards/share-dashboards-panels/#share-an-embed), [Grafana reverse proxy](https://grafana.com/tutorials/run-grafana-behind-a-proxy/), and [TestData scenarios](https://grafana.com/docs/grafana/latest/datasources/testdata/query-editor/#csv-metric-values).
