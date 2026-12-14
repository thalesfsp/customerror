# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.3.0] - 2026-12-14
### Added
- `CustomError` now implements `slog.LogValuer` (`LogValue() slog.Value`):
  structured logging emits safe metadata (`message`, `code`, `statusCode`,
  `retryable`, `retried`, `tags`) by default without dumping internal `Fields`
  or wrapped causes unless explicitly opted in.
- Added `WithLogFields(bool)` and `WithLogCauses(bool)` options to opt in to
  logging `Fields` or wrapped causes via `slog`.
- Added `WithConciseError(bool)` option so `Error()` can return only the
  caller's concise `Message` without prepending `Code` or appending causes,
  tags, fields, or retry state.
- Added `WithErrors(errs ...error)` option and `Unwrap() []error` (Go 1.20+
  multi-error unwrapping) so `CustomError` can wrap multiple causes and
  sentinels while keeping `errors.Is`, `errors.As`, and `WithIgnoreString`
  working across every attached cause.

### Changed
- **Panic hazard removal**: `New` and `Factory(...).New(...)` no longer panic on
  empty/short messages (`len < 3`, e.g. `"ok"`), short codes (`len < 2`), or
  non-standard/out-of-range HTTP status codes (e.g. `520`, `0`, `999`).
- `From(nil)` and `From((*CustomError)(nil))` now safely return `nil` instead
  of panicking.
- `From` now inspects the error chain via `errors.As` and flattens any inner
  `*CustomError` metadata into an immutable copy-on-decorate result (never
  mutating the original), so `To`, `IsErrorCode`, `IsHTTPStatus`, and
  `IsRetryable` see inner metadata beneath wrappers while preserving outer
  context and wrapped sentinels.
- `NewHTTPError` and `APIError` now handle `http.StatusOK` (`"ok"`) and
  unassigned HTTP status codes (e.g. `520` -> `"http 520"`) safely without
  panicking or emitting dangling separators.
- `NewErrorCode` and `Catalog` (`Set`, `Get`, `MarshalJSON`) now preserve the
  original casing of error codes (e.g. `rate_limited`, `not_found`,
  `channel_disabled`, `http_503`) instead of forcing them to uppercase.
- Updated the validator and test dependencies. The minimum Go version is now
  1.26.11. Development and CI use Go 1.27.4.
- The Go workflow runs `make ci`, matching the local lint, test, and coverage checks.

## [2.2.0] - 2026-07-03
### Added
- `Catalog` now implements `json.Marshaler`: `json.Marshal(catalog)` produces
  `{"name": ..., "custom_errors": {"<CODE>": <entry>, ...}}` with deterministic
  (sorted) keys, instead of an empty object (the underlying `*sync.Map` is not
  JSON-marshalable); nil or foreign entries stored directly into the map are
  skipped defensively.
- The `Set` type (the `Tags` container) is now safe for concurrent use:
  `Add`, `Remove`, `Contains`, `Empty`, `Size`, `Clear`, `Values`, `Each`,
  `String`, and `MarshalJSON` are guarded by an internal `RWMutex`. Calling
  other embedded treeset methods directly bypasses the lock (documented).

### Changed
- **Behavior change**: `Catalog.Set` now stamps the validated, uppercased
  error code on the stored entry itself (`Code`), so errors retrieved from a
  catalog carry their code by default - `Error()` gains the `CODE: ` prefix,
  JSON output includes `code`, and `IsErrorCode` matches. An explicit
  `WithErrorCode` still wins.
- `Copy` no longer deadlocks when `src` and `target` share the same `Tags`
  set, and merges tags via a snapshot so no lock is held across two sets.
- Lint: adopted `noinlineerr`, `funcorder`, and `wsl_v5` (replacing the
  deprecated `wsl`); constructors now precede methods and inline
  `if err := ...; err != nil` was split codebase-wide. No behavior changes.

## [2.1.0] - 2026-07-03
### Changed
- `IsCustomError`, `To`, `IsHTTPStatus`, `IsErrorCode`, and `IsRetryable` now
  traverse the error chain (`errors.As`), so a `CustomError` wrapped via
  `fmt.Errorf("%w")` or `Wrap` is found too. `From` intentionally keeps its
  previous semantics (only a direct `*CustomError` is treated specially).
- `Error()`/`APIError()` field output is now deterministic: fields are sorted
  by key (previously the order was random for more than one field).

### Fixed
- `Catalog.Set` no longer stores a nil entry when an ignore option
  (`WithIgnoreFunc`/`WithIgnoreString`) fires; it returns the new
  `ErrCatalogNilEntry` error instead (previously a later `Catalog.Get`/`MustGet`
  on that code panicked with a nil-pointer dereference).
- `Catalog.Get` no longer panics on a nil or non-`CustomError` entry stored
  directly into the map; it returns `ErrCatalogErrorNotFound`.
- `Wrap` no longer panics when `customError` is nil: the first non-nil
  additional error takes its place, and if every error is nil, `Wrap` returns
  nil. With nothing to wrap, the single error is returned as-is instead of
  emitting a dangling `". Wrapped Error(s): "` suffix.
- `Copy` is now nil-safe: a nil `src` is a no-op and a nil `target` is
  replaced with a fresh `CustomError` (previously both panicked).

## [2.0.0] - 2026-05-30
### Changed
- **BREAKING:** module path is now `github.com/thalesfsp/customerror/v2`.
- **BREAKING:** minimum Go is now 1.25 (`go.mod` `go 1.25.0`); CI runs Go 1.25.
- `From` returns a modified copy instead of mutating the original (safe for shared sentinels).
- `WithLanguage`/`WithTranslation`/`FormatError` no longer panic on invalid input; they degrade gracefully.
- `ErrorCode` validation is now strict/anchored: only letters, digits, and underscores are accepted.
- `Catalog.Get`/`MustGet` apply the provided options and return a copy (the stored entry is never handed out or mutated).
- `WithFields` merges into existing fields instead of replacing them.
- `Wrap` preserves the identity of every wrapped error (`errors.Is`/`errors.As` match all of them).
- Chinese language code corrected to ISO 639-1 `zh` (was `ch`); Italian "failed to" template spelling fixed.
- Dependencies updated to latest; linting migrated to golangci-lint v2.

### Removed
- **BREAKING:** removed the unused exported `CustomError.LanguageErrorTypeMap` field.

### Fixed
- `New` no longer terminates the process (`log.Fatalf`/`os.Exit`) on invalid input; it panics (recoverable).
- `NewHTTPError` (method) no longer mutates its receiver (no more "sticky" status code on reused factories).
- `MarshalJSON` no longer lets user fields clobber structural keys (`code`, `message`, `statusCode`, `tags`, `retryable`, `retried`).
- `Error()`/`APIError()` no longer emit dangling `". Tags:"`/`". Fields:"` for empty sets/maps.
- Instance factory methods honor ignore options without a nil type-assertion panic.
- Resolved the open Dependabot security advisories by upgrading dependencies.

## [1.1.1] - 2023-03-29
### Added
- Added `NewNotFoundError`.
- Added built-in languages constants.
- Now when using `WithLanguage`, it lookups for both `xy` and `xy-ZW`.
- Added translations to the prefix.

### Changed
- Improved error messages.
- ## [1.1.0] - 2023-03-26
### Changed
- Added Catalog of errors.
- Added support for translations.

## [1.0.17] - 2023-03-02
### Changed
- JSON error should only contain keys with content.

## [1.0.16] - 2023-03-02
### Changed
- Fixed `fields` `MarshalJSON`.

## [1.0.15] - 2023-03-02
### Added
- `WithField` which allows to pass a single Key/Value pair. `WithFields` which allows to set the whole map of fields. It's thread safe.

## [1.0.14] - 2023-02-16
### Added
- Added the ability to factorize (`NewFactory`) custom errors with pre-defined tags and fields.

## [1.0.13] - 2023-02-16
### Added
- Added the ability to add fields (`WithFields`) to the error enhancing the error message with structured information.

## [1.0.12] - 2022-10-21
### Added
- `WithIgnoreString` now also check the underlying error message for the given string.

## [1.0.11] - 2022-10-21
### Added
- Added the ability to categorize errors with a custom tags (`WithTags`) enhancing the error message tags.

## [1.0.10] - 2022-10-21
### Changed
- Fixed type in the `WithStatusCode` `Option`.

## [1.0.9] - 2022-10-21
### Added
- `WithIgnoreString` `Option` accepts a slice of strings.
- Added ability to create messages with just `StatusCode`, or just `Code`, but no `Message`. `StatusCode` takes precedence over `Code`.

## [1.0.8] - 2022-10-21
### Added
- `WithIgnoreFunc` `Option` which allows to ignore the error (return `nil`) under the specified condition.
- `WithIgnoreString` `Option` which allows to ignore the error (return `nil`) if `Message` contains the specified **string**.
- `NewHTTPError` test.

## [1.0.7] - 2022-10-20
### Added
- `NewHTTPError` for simple HTTP error messages, e.g.: "not found".

## [1.0.6] - 2022-10-04
### Changed
- Improved JSON representation/marshalling
- Added tests

## [1.0.5] - 2022-09-13
### Changed
- Updated deps

## [1.0.4] - 2022-08-08
### Added
- Updating github CI dependencies
- Updating CI to use Go 1.19
- Updating CI linter version
- Linting the code

## [1.0.3] - 2022-02-18
### Added
- Tests covering `.Is`.`

### Changed
- `.Is` is on a pointer instead of value.

## [1.0.2] - 2022-02-18
### Added
- API info is only added to error message on `APIError`.

## [1.0.1] - 2022-02-18
### Added
- Added ability to pre-append `Option`s.

## [1.0.0] - 2022-02-17
### Added
- Functional `Option`s.

### Changed
- `New` now implements the functional optional pattern.

### Removed
- Removed `SetStatusCode`.

## [0.0.2] - 2021-09-27
### Changed
- `Wrap` now accepts a list of errors.

## [0.0.1] - 2021-09-24
### Checklist
- [x] CI Pipeline:
  - [x] Lint
  - [x] Tests
- [x] Documentation:
  - [x] Package's documentation (`doc.go`)
  - [x] Meaningful code comments, and symbol names (`const`, `var`, `func`)
  - [x] `GoDoc` server tested
  - [x] `README.md`
  - [x] `LICENSE`
    - [x] Files has LICENSE in the header
  - [x] Useful `CHANGELOG.md`
  - [x] Clear `CONTRIBUTION.md`
- Automation:
  - [x] `Makefile`
- Testing:
  - [x] Coverage 80%+
  - [x] Unit test
  - [x] Real testing
- Examples:
  - [x] Example's test file

### Added
- [x] Ability to create custom errors.
- [x] Ability to create custom errors with code.
- [x] Ability to create custom errors with status code.
- [x] Ability to create custom errors with message.
- [x] Ability to create custom errors wrapping an error.
- [x] Ability to create static (pre-created) custom errors.
- [x] Ability to create dynamic (in-line) custom errors.
- [x] Ability to print a custom error with a dynamic, and custom message.
