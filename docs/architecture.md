# 🏛️ Architecture

The exporter is a small program without a database, a cache or background tasks. Prometheus asks, the exporter asks
AWS, and the answer goes back.

## 🧱 Components

```mermaid
flowchart TD
    subgraph entry["🚪 Entry"]
        MAIN["main<br/><i>creates the real dependencies</i>"]
        CMD["cmd<br/><i>commands, connect everything</i>"]
    end

    subgraph http["🌐 HTTP"]
        SRV["internal/server<br/><i>starts and stops</i>"]
        WEB["internal/web<br/><i>routes</i>"]
    end

    subgraph core["🎯 Core"]
        COL["internal/collector<br/><i>one scrape</i>"]
        MET["internal/metrics<br/><i>CloudWatch ↔ Prometheus</i>"]
    end

    subgraph input["📥 Input"]
        CFG["internal/config<br/><i>reads and validates</i>"]
        AWSH["internal/awshelper<br/><i>AWS credentials</i>"]
    end

    API(["☁️ GetMetricDataAPI<br/><i>interface</i>"])

    MAIN --> CMD
    MAIN --> AWSH
    CMD --> CFG
    CMD --> SRV
    CMD --> WEB
    CMD --> COL
    CMD --> MET
    COL --> MET
    MET --> API

    classDef e fill:#f3e5f5,stroke:#8e24aa,color:#4a148c
    classDef h fill:#fff3e0,stroke:#fb8c00,color:#e65100
    classDef c fill:#e8f5e9,stroke:#43a047,color:#1b5e20
    classDef i fill:#e1f5ff,stroke:#0288d1,color:#01579b
    class MAIN,CMD e
    class SRV,WEB h
    class COL,MET c
    class CFG,AWSH,API i
```

| | Package | Responsibility |
|---|---|---|
| 🚪 | `main` | Creates the AWS client and the clock, and gives them to the commands |
| ⌨️ | `cmd` | The commands. They only connect the other packages |
| ⚙️ | `internal/config` | Reads flags, environment variables and files, and reports every mistake at once |
| 🔄 | `internal/metrics` | Translates the queries to CloudWatch requests and to Prometheus metrics, and gets all the pages of the answer |
| 📈 | `internal/collector` | Does a scrape, and counts what happens |
| 🚏 | `internal/web` | The routes: `/metrics`, `/health`, the home page and the profiler |
| 🌐 | `internal/server` | The HTTP server, which stops without cutting the requests in progress |
| 🔐 | `internal/awshelper` | Loads the AWS credentials |
| 🐫 | `internal/camelcase` | `CPUUtilization` → `cpu_utilization` |

## 🔁 The life of a scrape

```mermaid
sequenceDiagram
    participant P as 📈 Prometheus
    participant S as 🌐 server + web
    participant C as 🎯 collector
    participant M as 🔄 metrics
    participant A as ☁️ CloudWatch

    P->>S: GET /metrics
    S->>C: Collect()
    Note over C: One scrape at a time,<br/>limited to 90% of writeTimeout
    C->>M: TimeRange() and GetMetricDataInput()
    M-->>C: one request with every query
    C->>M: Fetch()
    loop while there are pages
        M->>A: GetMetricData
        A-->>M: values, newest first
    end
    M-->>C: results
    alt ✅ it worked
        C-->>S: last finished value of each metric, up 1
    else ❌ error or timeout
        C-->>S: only the metrics of the exporter, up 0
    end
    S-->>P: 200 OK
```

What happens with each result:

```mermaid
flowchart LR
    R["📦 Result"] --> A{"Did CloudWatch<br/>fail?"}
    A -->|"yes"| X["❌ errors_total<br/>+ log"]
    A -->|"no"| B{"Has a value of a<br/>finished period?"}
    B -->|"no"| Y["🕳️ empty_total<br/>+ log"]
    B -->|"yes"| Z["✅ success_total<br/>+ metric"]

    classDef ok fill:#e8f5e9,stroke:#43a047,color:#1b5e20
    classDef bad fill:#ffebee,stroke:#e53935,color:#b71c1c
    classDef warn fill:#fff3e0,stroke:#fb8c00,color:#e65100
    class Z ok
    class X bad
    class Y warn
```

A metric with a problem does not affect the others.

## 🪟 The time window

CloudWatch needs a start and an end, and answers faster when they are aligned with the period. The exporter calculates
them from the time of the scrape, `metricStatPeriod` and `metricTimeWindow`:

```text
end   = now, rounded down to the period
start = end - metricTimeWindow
```

With the default values, at 11:06:25:

```text
 10:55          11:00          11:05   now    11:10
   ├──────────────┼──────────────┼──────●───────┤
 start                          end
   ◀────── metricTimeWindow ────▶
                  ◀── the value ─▶◀ in progress ▶
```

Of all the values, the exporter sends only the one of the last finished period. The others are there because CloudWatch
can take some minutes to have the data: if the last one has not arrived, the exporter sends the previous one.

🔀 When the metrics have different periods, there is still only one request. It covers the window and at least two
finished periods of **every** metric, and the exporter chooses the value of each one with its own period.

## 🧠 Design decisions

| Decision | Why | The other side |
|---|---|---|
| 📦 **One request for everything** | It is the fastest way, and one timeout is enough | No more than 500 metrics |
| 🚫 **No cache** | Simple, and the cost is easy to predict | Two Prometheus servers cost double |
| 🔒 **One scrape at a time** | The counters are consistent, and there are no parallel requests to AWS | A second scrape waits, and its limit includes the wait |
| 🏁 **Only finished periods** | The totals are right | The values are up to one period older |
| 🕐 **No CloudWatch time in the values** | Prometheus ignores the values of more than 5 minutes ago | The graphs are some minutes behind AWS |
| ⏱️ **90% of `writeTimeout`** | There is always time to answer `up 0` | CloudWatch has a little less time |
| 🛑 **Mistakes stop the start** | You find them when you deploy, and not later in an empty graph | A wrong file stops all the metrics |
| 🧰 **Standard library first** | Fewer dependencies to update | |

## 🔗 Continue

- 🛠️ [Development](development.md): the implementation, the tests and how to extend it
