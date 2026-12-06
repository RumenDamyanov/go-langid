# Contributing to go-langid

Thanks for helping with go-langid.

## Setup

1. Fork the repository.
2. Clone your fork.
3. Create a branch for the change.

## Tests and checks

```bash
make test
make quality
```

`make quality` runs `go vet` and the tests. The PHP package and the Rust crate in the same family must keep the same default thresholds and the same results on `testdata/samples.json`.

## Profiles

The files in `data/` are ranked trigram profiles built from public-domain UDHR translations. In the packages workspace, regenerate them with `langid/tools/build_profiles.py` and copy the result into the Go module, the PHP package, and the Rust crate.

## Pull requests

- Add tests for new behavior.
- Update the README and the wiki pages when the public API changes.
- Use a conventional commit such as `feat:`, `fix:`, `test:`, or `docs:`.

## Issues

Use the [GitHub issue tracker](https://github.com/RumenDamyanov/go-langid/issues). Include the Go version and a short sample that shows the result you expected.

## Code of Conduct

Be respectful and inclusive. See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
