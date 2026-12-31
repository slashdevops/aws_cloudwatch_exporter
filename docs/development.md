# 🛠️ Development

## 🏁 Prepare your machine

You need Go, in the version of [go.mod](../go.mod), and `make`. [Podman](https://podman.io/) only for the container
images.

```bash
git clone https://github.com/slashdevops/aws_cloudwatch_exporter.git
cd aws_cloudwatch_exporter
make        # linters, tests and the binary in ./build
make help   # every target
```

More in [How to build](build.md). [Architecture](architecture.md) has the diagrams of the packages and of a scrape.

## 💉 Dependency injection

Nothing in the packages creates an AWS client, reads the clock or writes to a global logger. They receive them:

```go
c := collector.New(config, queries, api, time.Now, logger)
```

`main.go` is the only place with the real ones:

```go
root, err := cmd.NewRootCmd(cmd.Dependencies{
	NewMetricDataAPI: newCloudWatchClient,
	Now:              time.Now,
})
```

So each test decides what AWS answers and what time it is, and the tests run without network or credentials.

### 🧱 SOLID in this code

| | Principle | Where |
|---|---|---|
| 1️⃣ | Single responsibility | `config` does not know about AWS, `collector` does not know about HTTP |
| 2️⃣ | Open/closed | `server` runs any `http.Handler`, and `web` exposes any metrics handler |
| 3️⃣ | Liskov substitution | The mocks of the tests replace the AWS client without changes in the code |
| 4️⃣ | Interface segregation | `GetMetricDataAPI` has one method. The AWS client has many more |
| 5️⃣ | Dependency inversion | `collector` depends on the interfaces `Queries` and `GetMetricDataAPI` |

## 🧪 Tests

```bash
make test                               # all, with the race detector
make go-test-coverage                   # the coverage, in the browser
go test ./internal/collector -run TestCollect -v
```

The AWS client is behind an interface with the only operation used, and the tests replace it with a function. It is the
[pattern of the AWS documentation](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/unit-testing.html):

```go
type mockGetMetricDataAPI func(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)

func (m mockGetMetricDataAPI) GetMetricData(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return m(ctx, params, optFns...)
}
```

Then each test writes its own AWS:

```go
api := mockGetMetricDataAPI(func(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return nil, errors.New("no permission")
})
```

✍️ Conventions:

- 📋 Tables of cases, with a name that says what each one checks
- 🐛 A bug fix has a test that fails without the fix
- 🎭 The tests of `cmd` run the complete commands, and only AWS is fake

## 🧩 Common changes

### ➕ A new option

1. Add the field to `Server` or `Application` in `internal/config/config.go`
2. Add the flag in `cmd`, with its default value, and bind it with `BindFlag`. The environment variable works without
   anything else
3. If it can have wrong values, check them in `Validate`, in `internal/config/loader.go`
4. Document it in [server.md](server.md)

### 📊 A new metric of the exporter

1. Add it to `ownMetrics`, in `internal/collector/collector.go`, and to its method `all()`
2. Create it in `newOwnMetrics`, and update it in `scrape` or `convert`
3. Document it in [prometheus.md](prometheus.md#-metrics-of-the-exporter)

### 🚏 A new route

Add it to `NewHandler`, in `internal/web/web.go`, and a case to its test.

## 🤖 Checks of a pull request

| | Check | What it does |
|---|---|---|
| 💬 | Commit messages | The title and the commits follow [Conventional Commits](https://www.conventionalcommits.org/) |
| 🧪 | Test | On Linux and Windows |
| 🔨 | Lint and build | Linters, vulnerabilities, format, `go fix`, struct alignment, and the build of every binary and image |
| 🔎 | Checks | The result of the ones above |
| 🛡️ | CodeQL | Security analysis, only when the Go code or the workflows change |

The type of the commits and of the title decides what runs:

| Type | What runs |
|---|---|
| `docs`, `chore`, `ci`, `style` | 🪶 Only the commit messages |
| `feat`, `fix`, `perf`, `refactor`, `revert`, `build`, `test`, or any type with `!` | 🏋️ Everything |

If one commit is of the second group, everything runs. ⚠️ So do not use `chore` for a change in the code or in the
dependencies: nothing would test it. For the dependencies, use `build(deps)`.

🍎 The tests on macOS run only by hand, because its machines are not always available:
`gh workflow run macos.yml --ref <branch>`.

`Commit messages` and `Checks` are required to merge. After that, the [release](release.md) is automatic.

## 📐 Style

- 🧰 The standard library before a new dependency
- 🪵 Logs with `log/slog`, a fixed message and the data in attributes: `logger.Error("reading file", "path", path)`
- 🔑 Never log environment variables or credentials
- ❗ Errors go up with context, `fmt.Errorf("reading %s: %w", path, err)`. Only `main` ends the process
