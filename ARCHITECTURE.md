# Fawusk architecture

Short map of the repository and rules for placing new code. Fawusk is a single
Go module (`fawusk`) plus the local engine module (`engine`, replaced via
`go.mod`); the root package is still `main` so the same binary serves GUI,
CLI, local web UI and archive orchestration.

## Directory map

| Path | Responsibility |
|---|---|
| `*.go` (root, `package main`) | Root orchestration and interfaces: Windows GUI (`gui_windows.go`, `faw4_ui.go`, `faw4_dialog_windows.go`), CLI and local web server (`cli*.go`, `uisrv.go`, `main_linux.go`), archive dispatch/creation/view (`core.go`, `archive_view.go`, `faw2.go`, `faw3.go`, `archive_*.go`), CustomAV integration (`customav*.go`, `faw_reader.go`, `preview.go`, `pack_review.go`), settings/updates/install helpers. |
| `internal/faw4/` | FAW 4 subsystem (own package `faw4`): pack, walk/read, crypto, streaming/cached extraction, recovery/repair, multi-volume/meta/lock/cleanup, platform helpers. Exports `Options`, `WithOptions`, `OptionsFrom`, `Pack`, `Walk`, `Plan`, `Repair`, `RepairArchive`, `NeedsPassword`, `ReadCatalogue`, `InputFiles`, `FirstInputFile`, `VolumeSuffix`, `Entry`, `EntryVisitor`, `Report`, `Sink`, `Hooks`, `SetHooks`, errors and limits. Root-facing compatibility names live in root `faw4_bridge.go`; hooks inject root settings/progress/CustomAV/preview/sink services. Tests live beside the code; `compat_test.go` contains test-only equivalents of the root wrappers. |
| `internal/l10n/` | Translation table and exact string translator `l10n.T` / `l10n.Table` with a language-provider hook. Root `l10n_bridge.go` installs the settings provider and keeps root `tr`/`englishText`. Do not translate user paths/names/archive bytes. |
| `engine/` | Separate Go module (`module engine`, Engine 1.4.0) with `internal/` codecs and format/compat code, `av/` antivirus scanners, `archive/` readers/writers, `facade/` unified facade and `cmd/fawarc`. Format codecs/scanners belong here, not in root. |
| `security/` | `fawsecurity` shared reader/metadata types and `customav_signatures.json`. |
| `cmd/fawusk/linuxui/` | Static assets for the Linux web UI (`index.html`, `app.js`, `style.css`). |
| `installer/` | Windows NSIS scripts/assets under `installer/windows/` and Linux packaging/sum scripts. |
| `docs/` | Format, testing, performance, platform and CustomAV docs, plus `docs/covers/`, `docs/licenses/`, `docs/releases/`, `docs/cooperation/`. |
| `.github/` | CI workflow (`workflows/build.yml`). |
| `winres/` | Windows resources, manifest, icon assets. |
| `dist/`, `reference/` | Existing release artifacts and upstream CustomAV reference copies; not Go code. |

## Where new code goes

- **FAW 4 format/codec/recovery/volume logic** -> `internal/faw4/`. Inside the
  package use `tr`/`l10n.T` for strings and `Hooks` for root services; never
  import `package main`. Exported FAW 4 API is wrapped in root `faw4_bridge.go`
  under the historic root names when root code needs it.
- **Translations** -> `internal/l10n/l10n.go` map; root strings still call `tr`
  through `l10n_bridge.go`.
- **Codecs, archive format readers/writers, CustomAV scanners** -> `engine/`
  modules/facade; root consumes them through the engine API.
- **Root archive orchestration, GUI, CLI, web API, CustomAV integration,
  settings** -> root `package main`, keeping platform suffixes (`_windows.go`,
  `_linux.go`, `_other.go`) and build tags correct.
- **Web UI markup/JS/CSS** -> `cmd/fawusk/linuxui/`; **installers/packaging** ->
  `installer/`; **documentation** -> `docs/` (or `ARCHITECTURE.md` for the
  layout); **CI** -> `.github/workflows/`.
- **Tests** live next to the code they cover. Root tests cover root
  dispatch/integration; `internal/faw4` tests cover FAW 4 internals and must
  keep working with the package's standalone defaults (`Hooks` zero values).
