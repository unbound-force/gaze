## 1. Matcher and config

- [x] 1.1 Add `internal/pathglob` with `Match`, `MatchAny`, `Validate` and `Rel`, with table tests
- [x] 1.2 Switch `internal/docscan/filter.go` to `pathglob.Match`; existing docscan tests pass unchanged
- [x] 1.3 Add `GazeConfig.Exclude` and validation in `config.Load`, with fixtures and tests

## 2. Scoring filters

- [x] 2.1 Add `crap.Options.Exclude`; filter scores in `crap.Analyze` before `buildSummary`; tests
- [x] 2.2 Wire the list into native `runCrap` and the report `runCRAPStep`
- [x] 2.3 Add `loader.ExcludePackages`; apply it in native `runQuality` and the report `runQualityStep`; tests
- [x] 2.4 Add `Providers.Exclude` and `Session.ExcludeQualityInputs`; apply in `wireExternalProviders`, `runQualityWithExternalAnalyzer` and `runExternalReportQuality`; tests

## 3. Protocol

- [x] 3.1 Add `InitializeParams.Exclude`, bump `ProtocolVersion` to 1.3.0, send the list from `Session.Initialize`; update fake analyzer and tests

## 4. Documentation

- [x] 4.1 Update `docs/protocol.md` (version, `initialize` params, configuration)
- [x] 4.2 Update `docs/reference/configuration.md` and `README.md`
- [x] 4.3 Add an AGENTS.md Recent Changes entry

## 5. Verification

- [x] 5.1 Run the CI-equivalent build, vet, lint and `go test -race -count=1` commands from `.github/workflows/`
