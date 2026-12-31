# ⚙️ Server configuration

You can write every option in a file, in an environment variable or, most of them, in a flag. When an option is in
more than one place, this is the order:

```mermaid
flowchart LR
    A["🚩 Flag"] -->|"wins over"| B["🌱 Environment<br/>variable"] -->|"wins over"| C["📄 Server file"] -->|"wins over"| D["🔧 Default"]
```

## 📄 The server file

This is a complete file with the default values:

```yaml
server:
  address: "127.0.0.1"
  port: 9690
  readTimeout: 2s
  writeTimeout: 30s
  idleTimeout: 60s
  readHeaderTimeout: 5s
  shutdownTimeout: 30s
  keepAlivesEnabled: true
  logFormat: text
  debug: false

application:
  metricStatPeriod: 5m
  metricTimeWindow: 10m
  metricsFiles:
    - metrics.yaml
```

The exporter uses the first of these that exists:

1. The path in `--serverFile`, by default `server.yaml` in the current folder
2. The same file name in `/etc/aws_cloudwatch_exporter/`

The file is optional. Without it there is a warning in the log, and the values come from the other places.

> [!IMPORTANT]
> Only `server start` reads the server file. The commands `metrics get`, `metrics display` and `metrics collect`
> use only flags and environment variables.

## 🌐 `server`

| Option | Flag | Environment variable | Default | Description |
|---|---|---|---|---|
| `address` | `--address` | `SERVER_ADDRESS` | `127.0.0.1` | Where to listen. ⚠️ Inside a container it has to be `0.0.0.0` |
| `port` | `--port` | `SERVER_PORT` | `9690` | |
| `readTimeout` | `--readTimeout` | `SERVER_READTIMEOUT` | `2s` | Time to read a request |
| `writeTimeout` | `--writeTimeout` | `SERVER_WRITETIMEOUT` | `30s` | Time to answer, see [below](#%EF%B8%8F-writetimeout) |
| `idleTimeout` | `--idleTimeout` | `SERVER_IDLETIMEOUT` | `60s` | Time to keep an unused connection |
| `readHeaderTimeout` | `--readHeaderTimeout` | `SERVER_READHEADERTIMEOUT` | `5s` | Time to read the headers of a request |
| `shutdownTimeout` | `--shutdownTimeout` | `SERVER_SHUTDOWNTIMEOUT` | `30s` | Time for the requests in progress to finish when it stops |
| `keepAlivesEnabled` | `--keepAlivesEnabled` | `SERVER_KEEPALIVESENABLED` | `true` | Reuse the connections |
| `logFormat` | `--logFormat` | `SERVER_LOGFORMAT` | `text` | `text` or `json` |
| `debug` | `--debug` | `SERVER_DEBUG` | `false` | More detail in the log |

## 📊 `application`

| Option | Flag | Environment variable | Default | Description |
|---|---|---|---|---|
| `metricsFiles` | `--metricsFiles` | `APPLICATION_METRICSFILES` | `metrics.yaml` | The [metrics files](metrics.md). Separate them with commas in the variable |
| `metricStatPeriod` | | `APPLICATION_METRICSTATPERIOD` | `5m` | Period of the metrics without their own `Period` |
| `metricTimeWindow` | | `APPLICATION_METRICTIMEWINDOW` | `10m` | How far back to look for values, at least two periods. See [The time window](architecture.md#-the-time-window) |

`server start` has no flags for the last two. The command `metrics get` does.

## ⏱️ `writeTimeout`

CloudWatch has **90%** of this time to answer. After that the scrape ends, and Prometheus receives
`aws_cloudwatch_exporter_up 0`. With the default `30s`, CloudWatch has 27 seconds.

🔗 The `scrape_timeout` of Prometheus should not be shorter, or it stops waiting before the exporter answers.
Its default is only 10 seconds.

## 🧪 Examples

With environment variables, useful in containers:

```bash
SERVER_ADDRESS=0.0.0.0 \
SERVER_LOGFORMAT=json \
APPLICATION_METRICSFILES=/config/databases.yaml,/config/queues.yaml \
aws_cloudwatch_exporter server start
```

With a file, and a flag that changes one of its values:

```bash
aws_cloudwatch_exporter server start --serverFile /etc/exporter/server.yaml --port 9999
```

## 🚪 Endpoints

| Path | What it is |
|---|---|
| `/metrics` | 📈 The metrics. 💸 Every request is a request to AWS |
| `/health` | 💚 Always `200 OK` while the server runs. It does not call AWS |
| `/` | 🏠 Links and the version |
| `/debug/pprof/` | 🔬 The [Go profiler](https://pkg.go.dev/net/http/pprof) |

> [!CAUTION]
> 🔓 There is no authentication and no TLS. Anyone who reaches the port can use the profiler, and make you spend
> money with `/metrics`. Do not expose it to the Internet.
