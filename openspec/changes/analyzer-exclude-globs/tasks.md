## 1. Matcher and config

- [ ] 1.1 Add `internal/pathglob` with `Match`, `MatchAny`, `Validate` and `Rel`, with table tests
- [ ] 1.2 Switch `internal/docscan/filter.go` to `pathglob.Match`; existing docscan tests pass unchanged
- [ ] 1.3 Add `GazeConfig.Exclude` and validation in `config.Load`, with fixtures and tests

## 2. Scoring filters

- [ ] 2.1 Add `crap.Options.Exclude`; filter scores in `crap.Analyze` before `buildSummary`; tests
- [ ] 2.2 Wire the list into native `runCrap` and the report `runCRAPStep`
- [ ] 2.3 Add `loader.ExcludePackages`; apply it in native `runQuality` and the report `runQualityStep`; tests
- [ ] 2.4 Add `Providers.Exclude` and `Session.ExcludeQualityInputs`; apply in `wireExternalProviders`, `runQualityWithExternalAnalyzer` and `runExternalReportQuality`; tests

## 3. Protocol

- [ ] 3.1 Add `InitializeParams.Exclude`, bump `ProtocolVersion` to 1.3.0, send the list from `Session.Initialize`; update fake analyzer and tests

## 4. Documentation

- [ ] 4.1 Update `docs/protocol.md` (version, `initialize` params, configuration)
- [ ] 4.2 Update `docs/reference/configuration.md` and `README.md`
- [ ] 4.3 Add an AGENTS.md Recent Changes entry

## 5. Verification

- [ ] 5.1 Run the CI-equivalent build, vet, lint and `go test -race -count=1` commands from `.github/workflows/`
