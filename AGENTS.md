# AgentRelay Repository Conventions

## Feature & Merge Audit Trail (留痕规范)

Every feature addition, significant bugfix, or branch merge into `main` must leave a permanent record across both Git history and `CHANGELOG.md`:

1. **Branch & Merge**: Implement changes on a dedicated branch (`feat/<slug>` or `fix/<slug>`). Merge into `main` with `git merge --no-ff <branch>` and a structured merge message summarizing user-visible changes, so `git log --graph` preserves every feature boundary.
2. **Changelog Entry**: Add a dated entry (`YYYY-MM-DD · <branch> → main`) under `## [Unreleased]` in `CHANGELOG.md` covering:
   - What changed (grouped by feature/fix)
   - Key added/modified file paths
   - Verification commands and device/test results
3. **TODO Sync**: Check off completed items or add follow-ups in `TODO.md` when applicable.
4. **Approval Gate**: Commit, merge, push, and publish releases only after explicit user confirmation.

**Completion criterion**: `CHANGELOG.md` contains the dated entry, `main` has the `--no-ff` merge commit, and all relevant checks pass before reporting completion.

## Build & Packaging Invariants

- **Android Go binary (`android/lib/arm64-v8a/libagentrelay.so`)**: Build with `CGO_ENABLED=0 GOOS=android GOARCH=arm64`. Building with `GOOS=linux` triggers `SIGSYS` (`faccessat2`) on non-Root Android 16.
- **Zero-Gradle APK build**: Run `javac` (with `-bootclasspath "<android.jar>;<core-lambda-stubs.jar>"`), `d8`, and `apksigner` under JDK 17 (`D:\Work\AgentRelay-Workspace\tools\android-build\jdk17`) and sign with `D:\Work\AgentRelay-Workspace\tools\android-build\agentrelay-debug.jks` so existing installs keep their Keystore identity and `trusted_peers.json`.
- **Windows GUI binary**: Build `./cmd/agentrelay` (`-ldflags="-s -w -H=windowsgui"`).
- **Verification baseline**: Run `go vet ./...`, `go test -count=1 ./...`, and `node --test internal/gui/permissions.test.cjs` before merging.
