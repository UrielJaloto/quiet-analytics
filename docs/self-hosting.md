# Self-hosting

quiet-analytics is one binary with three roles: `collector` receives beacons and writes them to Redpanda, `enricher` turns them into events in ClickHouse, and `api` serves the dashboard and the Stats API from PostgreSQL and ClickHouse.

## Requirements

| Component | Version |
|---|---|
| PostgreSQL | 18 |
| ClickHouse | 25.8 |
| Redpanda or any Kafka-compatible broker | Redpanda 25.2 |
| Container runtime | Docker 27 with Compose v2, or Kubernetes 1.30 with Helm 3 |

## Compose quickstart

```sh
docker compose -f env/compose.yaml --profile app up -d --build --wait
```

This starts PostgreSQL, ClickHouse, Redpanda, a one-shot `migrate` container, the product with its three roles on ports 8080 (dashboard and Stats API) and 8081 (collector), Prometheus on port 9091 and Grafana on port 3000. Open `http://localhost:8080`, sign up, add a site and paste the snippet shown in its settings into your pages.

Without `--profile app` only the three resources start, which is what the test suites use.

## Configuration

Every setting is an environment variable. Invalid values stop the process with an error naming the variable.

| Variable | Default | Rule |
|---|---|---|
| args | `collector enricher api` | each of `collector`, `enricher`, `api`, once; or exactly `migrate`; or exactly `version` |
| `QUIET_COLLECTOR_ADDR` | `:8081` | host:port |
| `QUIET_API_ADDR` | `:8080` | host:port |
| `QUIET_METRICS_ADDR` | `:9090` | host:port |
| `QUIET_BASE_URL` | `http://localhost:8080` | absolute http(s) URL without path; links in emails, cookie `Secure` when https |
| `QUIET_COLLECTOR_URL` | `http://localhost:8081` | absolute http(s) URL without path; used in the snippet |
| `QUIET_DATABASE_URL` | `postgres://quiet:quiet@localhost:5432/quiet?sslmode=disable` | pgx URL |
| `QUIET_CLICKHOUSE_URL` | `clickhouse://quiet:quiet@localhost:9000/quiet` | clickhouse-go DSN; the path is the database |
| `QUIET_KAFKA_BROKERS` | `localhost:9092` | comma-separated host:port, at least one |
| `QUIET_KAFKA_TOPIC` | `events.raw` | 1-249 chars `[a-zA-Z0-9._-]` |
| `QUIET_KAFKA_GROUP` | `quiet-enricher` | non-empty |
| `QUIET_KAFKA_PARTITIONS` | `6` | 1-256 |
| `QUIET_ENRICH_BATCH_SIZE` | `1000` | 1-100000 |
| `QUIET_ENRICH_FLUSH_INTERVAL` | `2s` | Go duration 100ms-60s |
| `QUIET_GEOIP_PATH` | empty | path to `dbip-country-lite-*.csv.gz` or `.csv`; empty = country unknown |
| `QUIET_TRUSTED_PROXIES` | empty | comma-separated CIDRs; empty = client IP is the connection address |
| `QUIET_REGISTRATION` | `open` | `open` or `invite_only` |
| `QUIET_SMTP_HOST` | empty | empty = email disabled |
| `QUIET_SMTP_PORT` | `587` | 1-65535 |
| `QUIET_SMTP_USERNAME` / `QUIET_SMTP_PASSWORD` | empty | PLAIN auth when username set |
| `QUIET_SMTP_FROM` | `quiet-analytics <noreply@localhost>` | `net/mail` address |
| `QUIET_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `QUIET_OTLP_ENDPOINT` | empty | OTLP HTTP endpoint URL; empty = tracing off |
| `QUIET_TRACE_RATIO` | `0.05` | 0-1, parent-based ratio sampler |
| `QUIET_SHUTDOWN_TIMEOUT` | `15s` | Go duration 1s-120s |

## Kubernetes

The chart in `env/chart/quiet` runs each role as its own Deployment and the migrations as a `pre-install,pre-upgrade` hook Job.

```sh
helm install quiet env/chart/quiet \
  --set secrets.databaseURL='postgres://quiet:<password>@postgres:5432/quiet?sslmode=require' \
  --set secrets.clickHouseURL='clickhouse://quiet:<password>@clickhouse:9000/quiet' \
  --set config.QUIET_KAFKA_BROKERS=redpanda:9092 \
  --set config.QUIET_BASE_URL=https://analytics.example.com \
  --set config.QUIET_COLLECTOR_URL=https://collect.example.com \
  --set ingress.enabled=true
```

To keep credentials out of Helm values, create a Secret with the keys `database-url`, `clickhouse-url` and `smtp-password` and pass `--set existingSecret=<name>`. Every non-secret variable goes under `config`.

## Country data

The country of a visitor comes from the DB-IP IP to Country Lite database (CC BY 4.0), published monthly. Download it and point `QUIET_GEOIP_PATH` at the file; the `.csv.gz` is read as is.

```sh
curl -fLO "https://download.db-ip.com/free/dbip-country-lite-$(date +%Y-%m).csv.gz"
```

Mount the file into the containers (a volume in Compose, a ConfigMap or PersistentVolume in Kubernetes) and restart the `enricher` after each monthly update. Without the file every visitor counts as country `ZZ`.

## Scaling

- Collectors are stateless: add replicas behind the load balancer freely.
- Enricher replicas share the topic through one consumer group, so more replicas than `QUIET_KAFKA_PARTITIONS` stay idle. Raise the partition count before adding replicas.
- Sessions live in the memory of the enricher that owns the visitor's partition. A rebalance moves partitions, so a session open at that moment is counted as two.
- The api role reads only; add replicas for dashboard and Stats API load.

## Backups

- PostgreSQL holds accounts, teams, sites, API keys, invitations and the daily salts. Back it up with `pg_dump`.
- ClickHouse holds the events. Back it up with `BACKUP DATABASE quiet TO Disk(...)` or the storage snapshots of your platform.
- The topic in Redpanda is a buffer; it needs no backup.

## Upgrades

Run the migrations before the new binary serves traffic. The Helm chart does this through its hook Job; with Compose, `up` runs the `migrate` service before `quiet` starts. A binary refuses to start when the database holds migrations it does not know, so roll back the image only together with the database.
