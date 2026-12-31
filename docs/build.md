# 🔨 How to build

`make help` lists every target. Add `MAKE_DEBUG=true` to see the output of each command.

## ✅ Lint, test and build

```bash
make            # clean, lint, test and build into ./build
make test       # only the tests
make vulncheck  # look for known vulnerabilities
```

## ⬆️ Update the dependencies

```bash
make go-mod-update
```

## 💻 Build for every platform

```bash
make build-dist      # binaries into ./dist
make build-dist-zip  # zip files and checksums into ./dist/assets
```

`GO_OS` and `GO_ARCH` select the platforms, e.g.: `make build-dist GO_OS=linux GO_ARCH=arm64`

## 🐳 Container images

These targets need [podman](https://podman.io/)

```bash
make build-dist
make container-build
```

The [release](release.md) publishes the images. To publish them by hand:

```bash
export REPOSITORY_REGISTRY_USERNAME=...
export REPOSITORY_REGISTRY_TOKEN=...
make container-login
make container-publish
```
