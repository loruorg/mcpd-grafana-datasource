# Contributing

Report a problem or an idea in the [issues](https://github.com/loruorg/mcpd-grafana-datasource/issues). For mcpd itself,
use the [mcpd repository](https://github.com/loruorg/mcpd/issues).

You need Node 24, Go 1.27.5 and Docker.

```sh
npm ci
npm run build                                      # the frontend, into dist/
go run github.com/magefile/mage build:linux        # the backend, into dist/
docker compose up                                  # http://localhost:3000
```

Compose starts Grafana with the plugin, the two dashboards and an alert rule, mcpd with invented runs of four agents, and
Prometheus. On a Mac with Apple silicon, build the backend with `build:linuxARM64`.

Before you open a pull request:

```sh
npm run typecheck && npm run lint && npm test
go vet ./pkg/... && go test ./pkg/...
docker compose -f docker-compose.yaml -f dev/docker-compose.test.yaml up -d && npm run e2e
```

Tick the box for the [Contributor License Agreement](CONTRIBUTOR_LICENSE_AGREEMENT.md) in the description.
