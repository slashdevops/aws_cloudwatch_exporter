# How to Release

This is the procedure about how to release a new version

```bash
git tag -a v0.0.1 -m "The first version"
git push origin v0.0.1
```

The [release workflow](../.github/workflows/release.yml) then builds the binaries, publishes the
container image to Docker Hub and creates the GitHub release. The version comes from the tag.
