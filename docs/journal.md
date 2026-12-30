# Journal

Marks: `[owner]`, `[agent]`, `[agent → owner]`. No mark = agent.

## 2026-12-14 — Stage 0a: tools

### CLAUDE.md
- [agent → owner] Learning cycle and pipeline drafted by agent from the spec; owner reviewed before writing.
- [owner] Journal and quiz live in the repo (`docs/journal.md`, `docs/quiz.md`).

### Go 1.27.5
- [agent] Options: brew / official .pkg / mise. Recommended brew.
- [owner] Chose brew. Why: "brew is already installed, it's simpler — same way for Go and the linter."
- [owner] Verified: `go version`, `go env`, built and ran hello (Mach-O arm64, 2.3 MB).
- [agent] Fix: `fish_add_path ~/go/bin` skips a non-existent dir — create it first.

### golangci-lint 2.16.0
- [agent] Options: brew / official install script (pinned) / go install (discouraged upstream). Recommended brew.
- [owner] Chose brew (same reason as Go).
- [owner] Ran on planted bug (unchecked `os.Remove`): build OK, `errcheck` caught it.
- [owner] Question: "would running the program fail too?" → [agent] No: Go returns the error as a value, it is silently dropped; Python would raise.
- [agent] Guess-before-run step was skipped this time.
- [owner] Question: "`a := os.Remove(...)` unused — fails like `x := 5`?" → [agent] Yes (`declared and not used: a`). `_` is the blank identifier, write-only (`cannot use _ as value`), unlike Python's `_` which is a real variable.

### kind 0.33.0 (cluster k8s 1.37.0)
- [agent] Options: kind / OrbStack built-in k8s / minikube. Recommended kind.
- [owner] Chose kind. Why: "simpler to install and it's what the spec says."
- [owner] Created cluster `padel`, `kubectl get nodes`, `docker ps`, deleted. Guesses recorded in quiz.md.
- [agent] Found: `kubectl` 1.33 was OrbStack's bundled binary (`/usr/local/bin` precedes Homebrew in PATH), skew vs server 1.37 exceeds ±1.
- [owner] Chose: brew `kubernetes-cli` + replace only the `/usr/local/bin/kubectl` symlink (not move Homebrew ahead in PATH — would change python3/ffmpeg). Now client 1.37.4. OrbStack updates may restore its symlink.

### Terraform 1.17.3
- [agent] Options: Terraform (hashicorp tap, BSL) / OpenTofu 1.13 (brew core, MPL). Recommended Terraform.
- [owner] Chose Terraform. Why: "it's what vacancies ask for."
- [agent] Bug in my instructions: fish single quotes turn `\\n` into `\n`, printf wrote a real newline into an HCL string → config invalid. Fixed with `printf '%s\n'`. Lesson: test shell snippets for fish.
- [owner] Ran init → plan → apply → plan → destroy with the `local` provider.

### AWS CLI 2.43.7
- [agent] Options: brew / official .pkg. Recommended brew. [owner] Installed via brew.
- [agent] brew pulled `python@3.15` as a dependency and relinked `/opt/homebrew/bin/python3` from 3.14 to 3.15. Checked: owner's `python3` in fish is python.org 3.14.0 (`/usr/local/bin` first in PATH) — unaffected. Revert if ever needed: `brew link --overwrite python@3.14`.
- [agent] Emulator landscape changed since the spec: LocalStack Community sunset (03.2026, token required); AWS released its own AWS Emulator (HTTPS :9297, in-memory, no IAM enforcement, Terraform support unconfirmed). Alternative: Floci (MIT, LocalStack-compatible).

### AWS Emulator (official, LTS)
- [owner] Chose AWS Emulator over Floci. Why: "it's in the spec and it's official."
- [agent] Wrote `deploy/aws-emulator/Dockerfile` (official recipe, aarch64 rpm) and `env.fish` (load only in a separate shell). Tested under fish: sts, s3 mb/ls, sqs create/list.
- [owner] Ran the same scenario incl. restart: resources gone after restart (in-memory by design).
- [agent] Open: Terraform against the emulator — not confirmed by AWS docs; check in stage 5.

### Stage 0a — status
- Done: Go, golangci-lint, kind, kubectl, Terraform, AWS CLI, AWS Emulator. helm/k9s — later, if needed.
- Next: 0b — AWS account. [owner] to check whether the old account is still open (may have been closed); if new — check current new-account credits, the spec assumes none.

## 2026-12-14 — Stage 0b: AWS account

- [owner] Registered a new AWS account (old one was closed). Plan: **Free**, $100 credits, ends 2027-06-14 (183 days) or when credits run out.
- [agent] Consequences: no SSO / IAM Identity Center / Organizations — enabling any of them auto-upgrades to Paid and burns credits immediately. Work user = IAM user. Spec assumption "no credits" is outdated (spec says pre-2025 account). Stage 8 must fit before 2027-06-14 or the account is upgraded to Paid by choice. Which services the Free plan blocks (ECS Fargate, RDS, NAT?) — unknown, check before stage 8.
- [agent] Finding: the account was created via "Sign up for AWS (new)" (console shows "Projects", IAM Security credentials → "Feature unavailable, activate advanced features"). In this experience: **no root user** — the AWS Builder ID owns the project account; MFA lives on the Builder ID (AWS Settings → Manage security and sign-in), lose all MFA devices = account unrecoverable; IAM users are programmatic-only (no console); CLI gets temporary credentials via `aws login` (no access keys). Source: AWS docs `accounts/latest/reference/sign-up-for-aws.html`, `sign-in-new.html`, `register-mfa-devices.html`.
- [agent] "Activate advanced features" requires the Paid plan, is **irreversible**, removes spend limits, creates an Organization with a root user for the management account. Do not click.
- [agent] Spec's 0b plan (MFA on root, IAM user, budget $10) does not fit this account: replaced by MFA on Builder ID → `aws login` profile → cost guard. No charges are possible on the Free plan; spend limits need the Paid plan and have a $20 minimum (`create-spend-limit.html`) — the $10 alert question moves to the moment of upgrade.
- [owner] Signs in with Builder ID email + password (no Google/Apple/GitHub/Amazon login) → MFA only on the Builder ID.
- [owner] Registered MFA on Builder ID: passkey (Touch ID). Path: settings.aws.com → Manage security and sign-in → Builder ID profile → Security → Register device.
- [owner] Added a backup MFA: authenticator app on phone (2 devices now). Sign-in check in a private window skipped by owner choice — [agent] the setup is visible on the Security page, but the sign-in prompt itself is unverified.
- [owner] Did the private-window check after all. Classic sign-in page (Root user / IAM user) says "An AWS account with that sign-in information does not exist" for the Builder ID email. Normal tab: sign-out/sign-in works without any MFA prompt.
- [agent] Classic page error is expected: it looks up root / IAM users, and this account has neither. No MFA prompt in the normal tab matches the docs' "trusted device" note. AWS docs do not give the console sign-in URL for an existing Builder ID — open point, being checked via settings.aws.com.
- [owner] Verified in a private window: https://settings.aws.com → Builder ID sign-in (email + password) → MFA prompt, signed in with the authenticator app code. MFA works. Console is reached from Settings (choose the project).

### CLI profile via `aws login`
- [agent] Options: `aws login` default profile / named profile `padel` / IAM user with access keys. Recommended named profile.
- [owner] Chose named profile `padel`. Why: "if there is another project, it gets its own profile and we don't mix them up."
- [owner] First ran `aws login` without `--profile` (created `[default]`), then `aws logout` + `aws login --profile padel`.
- [agent] Found: both sections pointed to the same `login_session`, cache is keyed by session → `default` still worked after logout+login. Removed `[default]` from `~/.aws/config` (backup in scratchpad). Checked: `aws sts get-caller-identity` without profile → `NoCredentials`. Project region: `eu-north-1` (set by `aws login`).
- [owner] Verified: `get-caller-identity --profile padel` → `assumed-role/AccountFullAccessRole/<session>`; `configure list` → keys of type `login`, region `eu-north-1` from config; without profile → `NoCredentials`. Arn guess skipped.
- [owner] Feedback: quiz question 3 assumed knowledge of roles vs access keys that was never explained. [agent] Quiz questions must be answerable from the brief.

## 2026-12-14 — Stage 0c-1: repository

- [agent] Found: global git email is the work address; a public repo would expose it in every commit.
- [owner] Commit email: GitHub noreply of the personal account Kairick, set per-repo only; global config (work) untouched.
- [agent → owner] License MIT ("doesn't matter much"). Repo under GitHub account Kairick.
- [owner] Accepted one exception to the pipeline: the initial commit goes straight to `main` (no branches/PRs exist yet). Everything after — issue → branch → PR.
- [owner] Global git email → Kairick noreply; Polydom folders (`~/Documents/polydom/`, `~/docs/polydom/`) get the work email via `includeIf` (`~/.gitconfig-polydom`). [agent] Checked on una-api, una-harness, this repo and a fresh repo elsewhere.

## 2026-12-14 — Stage 0c-2: Go module, layout, /health (issue #1)

- [agent → owner] Rest of 0c split into: 0c-2 module + `/health` + Makefile, 0c-3 CI, 0c-4 config + `slog`, 0c-5 Docker + compose with PostgreSQL. 0c-1 journal entries committed in this branch (no pushes to `main`).
- [agent] Router options: standard `net/http` / chi / gin-echo. Recommended `net/http`.
- [owner] Chose standard `net/http`. Why: "it got better in recent versions; we can write our own middleware and understand how it works."
- [agent] Layout `cmd/api` + `internal/httpapi`; port hardcoded `:8080` until 0c-4; `ReadHeaderTimeout` on the server (Slowloris).
- [agent] Verified: `make build test lint` green; `curl` → `GET /health` 200 `{"status":"ok"}`, `POST` 405, unknown path 404.
- [agent] Finding: the 405 response has `Allow: GET, HEAD` — a `GET` pattern in `ServeMux` also serves `HEAD`.
- [agent] Codex review of PR #2: (1) no `IdleTimeout`/`ReadTimeout` → idle keep-alive connections never closed — fixed, `IdleTimeout: 60s`; (2) router comment ignored that `GET` also serves `HEAD` — fixed. Re-checked: build/test/lint green, `GET` and `HEAD /health` 200.
- [owner] Read the diff, asked 2 questions in the PR (import path of `internal`, anonymous struct slice literal); [agent] answered there. Quiz in `docs/quiz.md`.
- [agent] Verified quiz claims by hand: importing `internal/httpapi` from another module → compile error `use of internal package ... not allowed`; `DELETE /health` → 405, nothing in the log.
- [agent] Comment fix after owner questions: status/headers are "committed" after `WriteHeader`, not "sent" — `net/http` buffers the response.

## 2026-12-14 — Stage 0c-3: CI in GitHub Actions (issue #3)

- [agent] Options: CI calls `make` / commands written in the workflow / hybrid (`make` + lint action). Recommended hybrid first.
- [owner] Asked how stages/dependencies work; [agent] explained jobs (parallel, independent VMs) vs steps (sequential), `needs:` for a later deploy stage.
- [owner] Chose commands directly in the workflow. Why: "CI should be readable on its own, without jumping to the Makefile." [agent] Changed recommendation to match; this is also the common pattern in Go projects on GitHub.
- [agent] Two jobs: `test` (build, vet, test -race) and `lint` (golangci-lint-action v9, golangci-lint v2.16.0). Go version from `go.mod`. `permissions: contents: read`. Added `make vet`; filled "Commands" in CLAUDE.md with a note to keep Makefile and CI in sync.
- [agent] Verified: CI green on PR #4 (`test` 40 s, `lint` 32 s, run in parallel). Planted bug (unchecked `os.Remove` in `main.go`) → `lint` red with annotation on `cmd/api/main.go:22`, `test` still green (compiles, `go vet` does not check unchecked errors). Reverted with `git revert`, no force-push.
- [agent] Codex review of PR #4: (1) `persist-credentials: false` on checkout — fixed; (2) CLAUDE.md: `make build` ≠ CI `go build ./...` — clarified; (3) pin actions to commit SHAs — hardening trade-off, left to owner.
- [owner] SHA pinning of actions: keep tags for now (read-only workflow, no secrets, 2 of 3 actions are GitHub's own). Possible later task: SHA pins + Dependabot.

## 2026-12-14 — Stage 0c-4: config and structured logs (issue #5)

- [agent → owner] Plan change: request-logging middleware split out to 0c-5 (owner wants to write middleware by hand to understand it); Docker/compose → 0c-6.
- [agent] Config options: by hand on stdlib / `caarlos0/env` / viper-koanf. Recommended stdlib.
- [owner] Chose stdlib by hand. Why: "the simpler option, and practice error handling."
- [agent] Log format options: always JSON / by `LOG_FORMAT`. Recommended by env.
- [owner] Chose `LOG_FORMAT`. Why: "separate format for different environments."
- [agent] `internal/config.Load()`: `PORT`, `LOG_LEVEL` (parsed by `slog.Level.UnmarshalText`), `LOG_FORMAT`; first invalid variable → error naming it. `main` → `run() error` pattern: `main` only prints the error and exits 1. `slog.SetDefault`; health handler logs via `slog.Error`. Table test with `t.Setenv`.
- [agent] Verified under fish: default → text log `addr=:8080`; `PORT=9090 LOG_FORMAT=json` → JSON log, `/health` on 9090; `PORT=abc` and `LOG_FORMAT=xml` → clear error, exit 1; `LOG_LEVEL=warn` → "listening" (INFO) suppressed.
- [agent] Codex review of PR #6: (1) `slog.Level.UnmarshalText` accepts offsets like `INFO+100` (verified: started and logged nothing) → explicit 4-value switch + test case; (2) server errors (port in use) bypassed slog and ignored `LOG_FORMAT` → `main` loads config (plain stderr, no logger yet), then `run(cfg)` errors go through `slog.Error`. Both fixed.
- [agent] Own finding while testing: "listening" was logged before the port was bound, so a busy port gave "listening" then an error. Now `net.Listen` first, then log, then `srv.Serve(ln)`; log shows the real bound address `[::]:8080`.
- [agent] Re-verified under fish: `LOG_LEVEL=INFO+100` → error, exit 1; busy port with `LOG_FORMAT=json` → one JSON ERROR line, exit 1, no false "listening".

## 2026-12-14 — Stage 0c-5: request-logging middleware (issue #7)

- [agent] Status wrapper options: own struct with embedding / `felixge/httpsnoop` / chi-gorilla logger. Recommended own struct.
- [owner] Chose own struct. Why: "want to see how it all works."
- [agent] Logger options: global `slog.Default()` / passed as a parameter. Recommended parameter.
- [owner] Chose parameter. Why: "simpler to test this way."
- [owner] Will write `statusRecorder` by hand (hands-on). [agent] wrote the rest: `logRequests`, `NewRouter(logger)` (health handler as a closure over logger), `run(cfg, logger)`, tests, stub for `statusRecorder`.
- [agent] Tests validated against a private reference implementation: pass on it; each of 4 broken variants (no default 200, no `Unwrap`, status always overwritten, `Write` not marking the header) fails a test. Real run on the reference: three log lines with 200 / 405 / 404.
- [owner] Wrote `statusRecorder` by hand, step by step with hints: embedding, constructor with default 200, `Status()`, own `WriteHeader` (record + forward), flag against a second `WriteHeader`, own `Write` (implicit 200), `Unwrap`. Mistakes along the way, each caught by the compiler or a test: named field instead of embedding; field and method both called `Status`; `:=` reading the field instead of `=` writing it; calling the field as a function; `WriteHeader` without forwarding (log said 405, client got 200 — caught by the old `TestHealth`); flag initialised to `true`.
- [agent] Hard spots for the owner (to revisit): pointers `*`/`&`, embedding vs named field, who calls the methods (interface + wrapper swapped in by middleware), zero values in struct literals. Agent lesson: name the file every time; explain the call flow before asking for code.
- [agent] Verified: `make build vet test lint` green; real run → three log lines 200 / 405 / 404, same as the reference. Fields stay exported (`RecordStatus`, `WroteHeader`) — owner's choice, harmless inside `internal/`.
- [agent] Codex review of PR #8: (1) 1xx status (e.g. 103) locks the recorded status; (2) `Flush` via `ResponseController`/`Unwrap` commits an implicit 200 without setting `WroteHeader`; (3) a handler panic skips the request log line.
- [owner] Decision (agent's proposal): (1) and (2) stay as known limitations — no 1xx, no streaming handlers today; (3) next small task, with a brief on `defer` (≈ Python `finally`).

## 2026-12-14 — Stage 0c-5b: recover panics (issue #9)

- [agent] Options: `defer` only in `logRequests` / separate `recoverPanics` middleware (`defer` + `recover` → 500) / leave as is. Recommended separate middleware.
- [owner] Chose separate middleware. Why: "more correct from an engineering point of view." Owner writes the `defer`/`recover` block; agent the rest.
- [agent] Chain `logRequests → recoverPanics → mux`; tests through a real server (`httptest.NewUnstartedServer`, `srv.Close()` before reading the log buffer — waits for the handler, no data race). Validated against a private reference: passes (also `-race -count=3`); each broken variant (no re-panic of `ErrAbortHandler`, no 500, no ERROR log, empty stub) fails a test.
- [owner] Wrote the `defer`/`recover` block. Along the way: empty `if` for `ErrAbortHandler` (abort swallowed, logged as an error, client got 200); log + 500 placed inside that `if` (logic inverted: ordinary panics swallowed silently, client got 200); typo `strck` in the log key — each caught by a test.
- [agent] Lesson shown by the tests: a recovered panic without a response gives the client `200 OK` — worse than the dropped connection before.
- [agent] Verified: `make build vet test lint` green, `-race -count=3` green, same as the reference; real run: 200 / 405 / 404 lines unchanged.
- [agent] Codex review of PR #10: (1) panic after a committed response: `http.Error` keeps the old status and appends "Internal Server Error" to a partial body; (2) `WriteHeader(0)` panic: recorder stores 0 before `net/http` rejects it → log `status=0`; (3) abort test accepted any request error; (4) test helper ignored body read errors. Fixed (3), (4) in tests: handler must have run, error must be `io.EOF`; body read error checked; 500 body checked. Re-verified `-race -count=5`; removing the re-panic still fails the abort test. (1), (2) — owner's decision.
- [owner] Decision on (1), (2): fix them now ("too many contortions otherwise" — asked the agent to write it).
- [agent] (1) `recoverPanics` now wraps `w` in its own `statusRecorder`; if the response has started, it logs the panic and re-panics with `http.ErrAbortHandler` (connection dropped, client sees a cut body instead of a "successful" one with junk appended). `logRequests` logs in `defer`, so aborted requests still get their line. (2) `statusRecorder.WriteHeader` forwards first, records after: an invalid code panics in `net/http` before anything is recorded → client and log both get 500. Tests: started response → 202 + `io.ErrUnexpectedEOF`, no 500 text appended; `WriteHeader(0)` → 500 in response and log. Each fix reverted alone → its test fails. `-race -count=10` green; real run 200 / 405 / 404 unchanged.

## 2026-12-14 — Stage 0c-6: Dockerfile + docker compose with PostgreSQL (issue #11)

- [owner] Before this task: "I barely understand anything yet; it feels like we didn't start with the simplest things." Decided: finish stage 0, then a Go basics course (exercises in `learn/`) before stage 1.
- [agent] Options for the run image: distroless/static / alpine / single-stage golang; for the DB password: in `compose.yaml` / `.env` + `.env.example`.
- [owner] Took both recommendations: distroless and the password in `compose.yaml`. Why: "looks fine."
- [agent] Multi-stage `Dockerfile`: `golang:1.27.5-alpine`, static build (`CGO_ENABLED=0`, `-trimpath`, `-s -w`) → `distroless/static-debian13:nonroot`. `compose.yaml`: `api` + `db` (`postgres:19-alpine`, `pg_isready` healthcheck, named volume, ports bound to 127.0.0.1); `api` waits for `db` healthy. `make up` / `make down`; CI job `docker`: `docker compose config --quiet` + `docker build`. No Go code changes.
- [agent] Verified: `make up` → db healthy, `curl /health` 200, JSON request log line in `docker compose logs api`, `psql` → PostgreSQL 19.0; image 8.6 MB, `exec sh` fails (no shell), user 65532 (nonroot); `make down` removes containers and network, keeps the volume.
- [agent] Codex review of PR #12: (1) `pg_isready` over the socket can pass during first init (temporary socket-only server) → fixed: `-h 127.0.0.1`; re-verified on a fresh volume. (2) Docker Engine < 28.0 lets LAN peers reach ports published on 127.0.0.1 → not applicable (Engine 29.8), noted only.

## 2026-12-15 — Go basics, lesson 1: variables and types (issue #13)

- [agent] Explanation: fixed types, `var` vs `:=`, `:=` creates and `=` changes, zero values, no implicit conversion (`int / int` drops the fraction). Exercise `learn/01_variables/`: `Price`, `PriceForMember`, `AveragePerHour` (stubs + test). Test checked against a private reference solution.
- [owner] Wrote all three functions by hand; used `=` (not `:=`) inside the `if`, so the discount reaches the outer `price`. Test, `go vet`, `golangci-lint` green.
- [owner] Own question before coding: converting an `int` variable to `float64` needs a new variable? [agent] Yes or inline; `float64(x)` makes a new value and leaves `x` an `int`.
- [agent] Tied to `internal/config/config.go`: `cfg := Config{...}` (22), `cfg.Port = port` (36), `Atoi` as a string → int conversion that can fail (29), `Config{}` as zero values (31).

## 2026-12-15 — Go basics, lesson 2: functions and errors (issue #13)

- [agent] Explanation: function syntax, multiple return values (`_` to drop one), errors as values (`error`, `nil`, `errors.New`, `if err != nil`) vs Python `raise`/`try`, `import` (unused import is a compile error). Exercise `learn/02_functions/`: `SplitBill`, `ParseHours`, `PriceFromText`. Test checked against a private reference solution.
- [owner] Wrote all three by hand. First run: 3 failures from two bugs, `ParseHours` returned `0, nil` instead of `hours, nil`; `PriceFromText` replaced the error with `errors.New("wrong hours")` instead of passing it up. Owner asked how to read test output; [agent] explained `--- FAIL`, `file:line`, got vs `want`, fix the lowest function first. Owner fixed both; test, `go vet`, `golangci-lint` green.
- [agent] Tied to our code: `cmd/api/main.go` (18–23 check at the top, 34 `run() error`, 44–47 pass the error up), `config.Load() (Config, error)`, `fmt.Errorf("PORT: %w", err)` as the way to add context without losing the original error.

## 2026-12-15 — Go basics, lesson 3: structs and methods (issue #13)

- [agent] Explanation: `type X struct` ↔ `@dataclass`, struct literal with field names (missing fields get zero values, `Court{}` all zero), exported = capital letter, methods with a receiver ↔ `self`, constructor `NewXxx` returning `(X, error)`, value receiver gets a copy (pointer receiver is lesson 4). Exercise `learn/03_structs/`: `Court`, `NewCourt`, `Price`, `Label`; stub without fields, so the test starts as a compile error. Test checked against a private reference solution.
- [owner] Wrote the fields, `NewCourt` and both methods by hand; test green on the first run, `go vet`, `golangci-lint` green.
- [agent] Tied to our code: `Config` struct, literal, `cfg.Port = port`, `Config{}` on error, `Load` as a constructor; `statusRecorder` (lowercase = package-private), `newStatusRecorder`, methods on `*statusRecorder` (why `*`: lesson 4), embedded field (lesson 5).
- [agent] Quiz question 2 was unclear (hypothetical `Rename` not marked as such); lesson: mark invented code in questions as "suppose someone added".

## 2026-12-15 — Go basics, lesson 4: pointers (issue #13)

- [agent] Explanation: assignment and calls copy values (vs Python names on shared objects), `&` address, `*T` pointer type, `*p` value at the address, auto-dereference for struct fields and `&` for pointer-receiver calls, pointer receivers for methods that change the struct, `nil` and the nil-dereference panic. Exercise `learn/04_pointers/`: planted value-receiver bug in `Rename`, `ApplyDiscount(*int)`, `NewCourt` returning `*Court`. Test checked against a private reference solution.
- [agent] Correction to lesson 3: the copy bug is silent for the compiler and `go vet`, but `golangci-lint` (staticcheck SA4005) catches it.
- [owner] Questions before coding: does `b = a` copy; when `*` vs `&`; `p = *p + 10` (compile error, needs `*p` on the left too; checked); can a function that got a value reach the caller's address (no: `&n` is the copy's address, shown by printing addresses).
- [owner] Fixed `Rename` with one `*`, wrote `ApplyDiscount` and `NewCourt`; test, `go vet`, `golangci-lint` green on the first run.
- [agent] Tied to our code: `newStatusRecorder` returns `&statusRecorder{...}`, pointer receivers, middleware and handler share one recorder through the same address (a value would log 200 always); `&http.Server{...}`, `*slog.Logger` in `main.go`.
- [owner] Follow-up: nil pointer is not "returning nil", it is nil; `var c Court` vs `&Court{}` vs `var c *Court`.

## 2026-12-15 — Go basics, lesson 5: interfaces and embedding (issue #13)

- [agent] Explanation: interface ↔ `Protocol`, satisfied implicitly by having the methods (checked at compile time), a function taking an interface calls only its methods, embedding (field with only a type, fields and methods lifted), overriding a lifted method and calling the inner one explicitly (↔ `super()`). Exercise `learn/05_interfaces/`: `Coach.Price`, `Total(a, b Priced)`, `MemberCourt` embedding `Court` with its own `Price`. Test checked against a private reference; without the override it fails with 80/140.
- [owner] Wrote all three steps by hand; test, `go vet`, `golangci-lint` green on the first run.
- [agent] Tied to our code: `statusRecorder` = the same shape as `MemberCourt` (embedded `http.ResponseWriter` interface, own `Write`/`WriteHeader`, `Header` lifted, `r.ResponseWriter.WriteHeader` as `super()`); `next.ServeHTTP(rec, r)` works because `*statusRecorder` satisfies `http.ResponseWriter` — why the handler cannot tell; `http.Handler` lets middleware nest.

## 2026-12-15 — Go basics, lesson 6: functions as values, closures, defer (issue #13)

- [agent] Explanation: function types (`func(int) int` ↔ `Callable`), function literals (↔ multi-line `lambda`), closures that keep and change outer variables (no `nonlocal` needed), decorators (take `next`, return a wrapper), `defer` ↔ `finally`, `defer func() {...}()`. Exercise `learn/06_closures/`: `Discounter`, `Counter`, `WithFee`, `defer` in `Process`. Test checked against a private reference (`-race`).
- [owner] Wrote `Discounter`, `Counter`, `WithFee` and the `defer` line by hand. Did not understand what `Process` models and replaced `"work "` with `"end"` (log `"start endend"`); [agent] walked both paths line by line; owner restored `"work "`; test, `go vet`, `golangci-lint` green.
- [agent] Tied to our code: `health(logger)` closure, handler passed as a value to `mux.HandleFunc`, `logRequests` = `WithFee` shape, nested middleware = nested `WithFee`, `http.HandlerFunc(...)` as a type conversion to an `http.Handler`, `start` captured for `defer`, `defer` request log, `recover()` in `defer` ↔ `except`.

## 2026-12-15 — Go basics, finale: walkthrough of `/health` (issue #13)

- [agent] Built and ran the server on :18080, `curl` → 200 `{"status":"ok"}`, POST → 405, `/nope` → 404; three request log lines. Walked one `GET /health` through `main.go` → `router.go` → `middleware.go` → `status_recorder.go` in 23 steps, each tied to a lesson.
- [owner] Explained in own words: why the middleware sees the status (mechanism completed by [agent]: `rec` passed instead of `w`, interface hides it, same pointer), why the `defer` log line has the final values, why a 405 from `mux` is logged (`logRequests` wraps `mux`).
- Course result: lessons 1–6 and the finale done in one day; every line of `internal/httpapi` now maps to a lesson. Not covered yet: slices, maps, `for`/`range`, goroutines — to brief when stage 1 needs them.

## 2026-12-15 — Go basics: Codex review of PR #14

- [agent] Codex review, 4 findings, all real and fixed: (1) lesson 2 tests accepted any error for `"abc"`, so replacing the `Atoi` error passed → `ParseHours("abc")` and `PriceFromText("abc")` must return a `*strconv.NumError` (`errors.As`); (2) lesson 6 `TestCounter` passed with one shared, reset count → first counter must return 4 after a second one is made; (3) README did not say the files now hold finished solutions with the original TODO prompts → note added; (4) README called Python "pass by reference" → reworded (names share one object; Go copies values, a pointer makes sharing explicit).
- [agent] Verified: owner's solutions still pass; each broken variant (generic error for `"abc"`, shared counter) now fails its test; `go vet`, `golangci-lint` green. Tests were strengthened, not weakened.

## 2026-12-16 — Stage 1 plan and task 1-1 brief (issue #15)

- [agent] Stage 1 split into 1-1 free slots as a pure function, 1-2 DB connection, 1-3 migrations, 1-4 query layer + tests on real PostgreSQL, 1-5 `GET /clubs/{id}/slots`. [owner] Accepted the order.
- [agent → owner] Bookings do not exist until stage 2 (their model is a stage 2 brief), so in stage 1 busy intervals are an input parameter, no bookings table. [owner] Yes.
- [agent] Options for cutting a day into slots: A fixed grid from opening, back to back; B start every 30 min; C as B with length chosen by the client. Recommended A.
- [owner] Chose A. Why: in the owner's real club slots are fixed one-hour blocks and cannot be chosen otherwise; other clubs use 90 min because an hour is often too short for a full game. So slot length (60/90) is a club setting.

## 2026-12-16 — Go basics, lesson 7: slices and loops (issue #15)

- [owner] Question before the lesson: doesn't a slice need its length at creation? [agent] That is an array (`[3]int`, length in the type); a slice is `{ptr, len, cap}` over an array, `append` grows it and moves to a new array when `cap` runs out, so `s = append(s, x)`.
- [owner] Question: how does a slice from index 2 to 4 of a 5-element array look? [agent] `a[low:high]` as in Python (half-open, no negative indexes or step), but it shares memory instead of copying; shown with `go run`: writing through the slice changes the array, `append` within `cap` overwrites the array's next element, past `cap` it moves and the link breaks; `slices.Clone` for a real copy.
- [agent] Exercise `learn/07_slices/`: `Total`, `HourStarts`, `FreeHours` (simplified "schedule minus bookings"), planted bug in `Shift` (`range` value is a copy; caught by `ineffassign`). Test checked against a private reference solution.
- [owner] Wrote all four by hand; fixed `Shift` by writing back through `hours[n]`. Test (`-race`), `go vet`, `golangci-lint` green. [agent] Style notes only: `sum += p`, a flag name that says what it means (`taken`), `break` once found, `hours[i] += delta` without the copy.

## 2026-12-16 — Task 1-1: `internal/availability` (issue #15)

- [owner] Asked the agent to write the API, code and tests in one go and explain `time` afterwards (the API sketch was not shown before the code).
- [agent] `Interval` [Start, End) with `Overlaps`, `Schedule` (time zone, `Open`/`Close` as wall-clock offset from midnight, `SlotLength`), `FreeSlots(schedule, date, busy) ([]Interval, error)`. Opening time is built with `time.Date(..., minute, ..., loc)` from the wall clock, not midnight + duration, so a DST night does not move it. Closing past midnight is not supported (validation error).
- [agent] Tests: table-driven (60/90 min, last slot not fitting, busy slot, busy across two slots, busy ending at slot start, another day), DST day in Europe/Prague (2026-03-29: 08:00 local = 06:00 UTC), invalid schedules; property-based with `pgregory.net/rapid` (new dependency, chosen by the agent: shrinks failing cases; `testing/quick` is frozen): slot length, inside opening hours, no overlap with busy, ordered, nothing free lost.
- [agent] Mutation check by hand: inclusive boundaries, last slot past closing, open = midnight + duration — each makes a test fail. The DST bug is caught only by the DST test, not by the property test (it does not check where the grid starts).

## 2026-12-16 — Task 1-1: slot length fixed at one hour (issue #15)

- [owner] Before the PR: with 60/90 min slots, 30 minutes can be left over at the end of the day and lost. [agent] Confirmed: the code dropped the remainder silently (e.g. 90 min, 08:00–22:00 → 30 min lost), and a test pinned that as correct. Options: 1 reject hours that are not a whole number of slots, 2 sell a shorter last slot, 3 grid from closing (gap in the morning); also per-court length, per-time-of-day length, client-chosen length (C).
- [owner] Decided: one slot length for everyone, 60 min. Why: our base is Batumi, where slots are one hour; two slots in a row make two hours, a normal length for an americano (three is awkward). Clubs with both 60 and 90 at once would leave gaps. Example hours 08:00–23:00; opening hours stay a club setting.
- [agent → owner] Leftover still possible with hours like 08:00–22:30, so option 1: opening hours must be a whole number of slots, otherwise a validation error. Proposed by the agent, not picked by the owner explicitly.
- [agent] `SlotLength` is now a package constant, removed from `Schedule`. Tests: 90 min cases replaced by "club opening on the half hour" and an invalid 08:00–22:30 schedule; table tests use `Asia/Tbilisi` (Batumi, no DST), the DST test keeps `Europe/Prague`; property test generates whole-hour opening hours and checks a new property: without busy intervals slots cover the opening hours back to back. 20 000 random checks green; removing the new validation fails a test.

## 2026-12-16 — Task 1-1: Codex review of PR #16

- [agent] Codex review, 5 findings, all real and fixed; each fix has a test that failed on the old code first.
  1. Clock-change day: validation checked wall-clock hours, the loop used real time. Prague 2026-03-29 02:30–03:30 (does not exist that day) returned no slots and no error; the property test could hit it and fail at random. → `FreeSlots` checks the real span after resolving the time zone (positive, whole slots), else an error; deterministic test `TestFreeSlotsNonexistentHours`; the property test allows an error only on a clock-change day.
  2. Sub-minute hours (08:00:30) were silently cut to whole minutes, offering time before opening. → validation: whole minutes only.
  3. Empty busy interval [09:30, 09:30) removed the 09:00 slot. → `Overlaps` is false for empty or inverted intervals; table case.
  4. The property test used the same `Overlaps` as the code, so a bug there could pass both. → independent `shareTime` (later start before earlier end) in the test; table case "busy interval inside a slot" (09:30–09:45, quiz question 1). Mutation check: `Overlaps` that misses inner bookings now fails the property test.
  5. DST test used `Errorf` on the count, then `got[0]` would panic and abort the package — exactly quiz question 3 of this task, written by the agent. → `Fatalf`.
- [agent] `make vet test lint` green, 50 000 property checks green.
- [agent] Mistake: rapid's failure files (`testdata/rapid/*.fail`, left from the agent's mutation checks) were committed with `git add -A`; found by [owner]. Removed, `testdata/rapid/` added to `.gitignore`.

## 2026-12-16 — Task 1-2: PostgreSQL pool and `/ready` (issue #17)

- [agent] Brief: connection pool ↔ SQLAlchemy `engine`, one per process, passed down like `logger`; `context.Context` from scratch (timeout via `WithTimeout` + `defer cancel()`, `r.Context()` cancelled when the client leaves; ↔ `asyncio.timeout`); `/health` (process alive, no DB) vs `/ready` (DB answers, 503 otherwise).
- [owner] Choices: (1) `pgx` directly, not `database/sql` or `lib/pq` — "simpler and convenient, fits our needs"; (2) start without the DB, `/ready` 503 until it is back — "explicit, no accidental restarts"; (3) `DATABASE_URL` required, no default — "see the problem explicitly".
- [agent] `pgxpool.New` in `run` (parses the URL; malformed → exit 1; connections open on demand), startup ping only logs; `httpapi.Pinger` interface (`*pgxpool.Pool` satisfies it), `GET /ready` with a 2 s timeout, shared `writeStatus` for `/health` and `/ready`; `DATABASE_URL` in `config`, `Makefile` (`?=`, overridable) and `compose.yaml` (host `db`).
- [agent] Tests: `/ready` with a fake pinger (200 / 503, ping context has a deadline ≤ 2 s), `/health` never pings, missing `DATABASE_URL` is an error. Mutation check: removing the timeout or the required check fails a test.
- [agent] Real scenario: `make up` → `/ready` 200; `docker compose stop db` → `/ready` 503, `/health` 200; `start db` → `/ready` 200, api restart count 0. Without a DB at start: warning, `/ready` 503, `/health` 200. No `DATABASE_URL` → `DATABASE_URL: required, not set`, exit 1. Malformed URL → exit 1, pgx masks the password (`padel:xxxxx@`). Password never in logs.
- [owner] Reading the diff: asked when `defer pool.Close()` runs (at the end of `run`, which blocks in `srv.Serve` while the server works). [agent] Found: on SIGINT/SIGTERM the process dies, deferred calls never run, in-flight requests are cut. [owner] "Write it down, later" → issue #18, graceful shutdown before stage 7.
- [owner] Why `health` in `router.go` but `ready` in its own file? [agent] History, not a rule; in Go a package is a directory, files share names without imports, so layout is only for reading. [agent → owner] One file per endpoint, `router.go` only registers routes, shared `writeStatus` in `respond.go`.
- [owner] Should `DATABASE_URL` be split into user/password/host variables? [agent] Options: a keep, b `PG*` now, c keep until a real secret appears (stage 7/8). [owner] Chose c → issue #19.

## 2026-12-16 — Task 1-2: Codex review of PR #20

- [agent] Codex review, 3 findings, all reproduced first and all real; each fix has a test or a check that failed on the old code.
  1. Malformed `DATABASE_URL` could print the password: pgx masks it only in some typos; with "@host" missing (`postgres://padel:s3cret/padel`) the parse error quotes it verbatim. The earlier journal line "pgx masks the password" was checked on one typo only — wrong as a general claim. → `openPool` returns a fixed error naming `DATABASE_URL`, pgx's message is dropped; `cmd/api/main_test.go` with four typos (the old wrap fails it).
  2. `make run` interpolated the URL into the recipe, and make prints a recipe before running it: an overridden URL with a real password would show in the terminal; make would also eat a `$` in it. → the shell applies the default (`$${DATABASE_URL:-...}`), the env value is never printed; tested on make 3.81: default, env with `$`, override with a wrong password (→ 503, password not in the log).
  3. Whitespace-only `DATABASE_URL` passed the required check; pgx reads it as "no options" and falls back to PG* variables or a local socket (reproduced: `user=kairick database=`). → `strings.TrimSpace`; test case.
- [agent] Housekeeping: a test server from the agent's own check was left listening on :18085 (pkill pattern missed the go-build path); found by checking the ports, killed by PID.

## 2026-12-17 — Task 1-3 brief: migrations (issue #21)

- [agent] Brief: a migration ↔ an Alembic revision (numbered file, version table, `upgrade head`); in Go no ORM models, so no autogenerate: migrations are plain SQL and the DB schema is the source of truth. Options: A goose, B golang-migrate, C Atlas (declarative). Running: 1 separate command, 2 own `cmd/migrate` binary with `embed`, 3 API applies at startup. Recommended A + 1.
- [owner] Chose golang-migrate. Why: plain SQL in both, the difference is only in how migrations are run.
- [owner] Asked whether running option 1 forces goose. [agent] No: the link was only in the agent's recipe (`go tool goose`); golang-migrate's CLI needs build tags for the Postgres driver, which `go tool` cannot pass. Options: 1a the `migrate/migrate` image as a compose service, 1b `brew install` (version not pinned, CI installs separately). [owner] Chose 1a. Own binary (2) deferred to stage 7 (Kubernetes Job).
- [agent] Two corrections to the brief table: both tools take a lock against parallel runs (not a goose advantage); and "golang-migrate leaves half a migration applied" is wrong for PostgreSQL. Checked on a throwaway DB: a file with a good `CREATE TABLE` then a broken one left no table (PostgreSQL runs a multi-statement query as one implicit transaction), but the version stays "dirty" and the next `up` refuses until `force`. Explicit `BEGIN`/`COMMIT` kept anyway, so the file says it and does not rely on that protocol detail.
- [owner] Schema: same opening hours every day; ids `bigint generated always as identity`.

## 2026-12-17 — Task 1-3: migrations (issue #21)

- [agent] `migrations/000001_create_clubs_courts`: `clubs` (name, timezone, opens_at, closes_at as `time`), `courts` (club_id → clubs, name). CHECKs mirror `availability.Schedule`: closing after opening, whole minutes, whole hours between them (opening on the half hour allowed, `24:00` allowed as in Go). Timezone is not checked by the DB; the Go code must check it with `time.LoadLocation` when it loads a club (1-4) — nothing reads the column yet.
- [agent] Decisions not in the brief: names with at least one non-whitespace character; `UNIQUE (club_id, name)` for courts, which is also the index for "courts of a club" (PostgreSQL does not index foreign keys by itself); no `ON DELETE CASCADE`, so deleting a club with courts fails instead of silently deleting them (and later their bookings).
- [agent] compose service `migrate` (`migrate/migrate:v4.20.1`, profile `tools`, `migrations/` mounted read-only), `make migrate` / `make migrate-down` (one step; bare `down` would roll back everything). CI job `migrations`: up, up again, down all, up. `migrations/` added to `.dockerignore` (the api image does not need it).
- [agent] Real scenario on the compose DB: up → tables created, version 1; second up → `no change`; valid clubs (08:00–23:00, 08:30–22:30, 08:00–24:00) inserted; rejected by the DB: closing before opening, 08:00–22:30, 08:00:30, blank name, explicit id, duplicate court name, court of a missing club, deleting a club with courts; `make migrate-down` → only `schema_migrations` left; up, `down -all`, up work. `make up` does not start `migrate`, `/ready` 200. `make vet test lint` green.

## 2026-12-17 — Task 1-3: Codex review of PR #22

- [agent] Codex review, 2 low findings, both reproduced on the old migration and real:
  1. `CHECK (btrim(name) <> '')` let a tab-only name in: one-argument `btrim` strips only spaces. → `CHECK (name ~ '\S')` (at least one non-whitespace character); tab, newline, empty and spaces-only names now rejected, `'Batumi Padel'` and Cyrillic names accepted, for clubs and courts.
  2. Journal and migration comment said the timezone "is checked by the Go code", but nothing reads the column yet; `'Mars/Olympus'` is accepted. → wording fixed: the check (`time.LoadLocation` when loading a club) is part of 1-4.
- [agent] The migration file was edited instead of adding `000002` (quiz 1-3, question 1): it is not merged and exists nowhere else; the local compose DB was rolled back and migrated again.
- [agent] Codex found nothing else (compose service, Makefile, CI, CHECKs vs `Schedule` validation including `24:00`).

## 2026-12-17 — Task 1-4 brief: query layer and DB tests (issue #23)

- [agent] Brief: a query layer ↔ a repository over asyncpg / SQLAlchemy Core; `QueryRow(...).Scan(&...)` ↔ `fetchrow`, `pgx.ErrNoRows` ↔ `NoResultFound`. Options for queries: A pgx by hand, B sqlc (generated from SQL, checked against the schema), C ORM. Options for the test DB: a testcontainers-go, b compose DB with `TEST_DATABASE_URL`. Recommended A + a.
- [owner] Chose A. Why: "I lack exposure to SQL code." Chose a. Why: "that is the right way."
- [agent] Product question for 1-5: slot response grouped by court, by time (free courts per slot), or flat. [owner] Chose by time, as it fits group booking (stage 3).

## 2026-12-17 — Task 1-4: `internal/store` (issue #23)

- [agent] `Store` over the pool; `GetClub` → `Club` with an `availability.Schedule` (`time` columns via `pgtype.Time`, microseconds since midnight, 24:00 kept), not found → `ErrNotFound` wrapped with `%w`; `ListCourts` ordered by id, empty non-nil list for a club without courts (and for an unknown club: call `GetClub` first).
- [agent] Time zone check (left from the 1-3 review): `time.LoadLocation` plus rejecting `""` (LoadLocation reads it as UTC) and `"Local"` (the server's own zone). Checked: the distroless image has `/usr/share/zoneinfo`, so this works in the container too (matters for 1-5).
- [agent] Tests: `TestMain` starts `postgres:19-alpine` once per package (testcontainers-go), applies the real `migrations/` with golang-migrate as a library (same tool as `make migrate`); each test inserts its own rows, no cleanup. Cases: 08:00–23:00, 08:30–22:30, 08:00–24:00 round trip; loaded schedule → `FreeSlots` gives 15 slots from 08:00 +04; unknown id; bad zones; courts order, other club's courts, empty list.
- [agent] Mutation check: dropping the "" / Local check, a wrong unit (ns instead of µs), the `ErrNoRows` mapping, or the non-nil empty list each fails a test. Dropping `ORDER BY` passed at first: a small table comes back in insert order, and an `UPDATE` of an unindexed value is a HOT update that keeps the row's place in a bitmap scan (seen with `ctid` + `EXPLAIN`). The test now renames a court (indexed column → new row version further in the table), and without `ORDER BY` it fails.
- [agent] `make vet test lint` green; store tests take ~3 s locally (container start).

## 2026-12-17 — Task 1-4: Codex review of PR #24

- [agent] Codex review, 4 low findings, all real; the first two reproduced before fixing:
  1. `time.LoadLocation` accepts any zone file on the host, not only places: `posixrules` and `EST5EDT` gave UTC−5, `Etc/GMT+4` is UTC−4 (inverted sign), `UTC` and `Factory` load too. → the check is now one rule instead of two special cases: an IANA `Area/Location` name (contains `/`, not `Etc/`); covers `""` and `Local` as well. Test cases added; the old check fails them.
  2. The courts test also passed with `ORDER BY name DESC` (two courts: id order matched one of the name orders), and its comment promised "storage order" without `ORDER BY`, which PostgreSQL does not guarantee. → three courts whose id order differs from name order both ways; comment says "no guaranteed order". Mutation check: no `ORDER BY`, `ORDER BY name`, `ORDER BY name DESC` each fail.
  3. The golang-migrate migrator was never closed, its connection stayed open for the whole test run. → `defer mig.Close()`.
  4. `go test -timeout` starts counting only inside `m.Run`, so a stalled container start could hang the run. → setup context with a 3-minute deadline. Limit: `mig.Up` takes no context, a DB that stops answering during migrations is not covered.

## 2026-12-18 — Task 1-5a brief: free courts per slot (issue #25)

- [agent → owner] 1-5 split in two (whole task ~250–300 lines): 1-5a grouping as a pure function, 1-5b HTTP endpoint. Proposed by the agent; the owner answered for 1-5a without objecting, not confirmed explicitly.
- [agent] Brief: `FreeSlots` is per court, the response is per time (owner's choice in 1-4). The function works with court ids, not `store.Court`: `store` imports `availability`, and Go forbids import cycles (in Python a cycle sometimes works, sometimes `ImportError`). Busy time stays per court, `nil` until stage 2. Options: A build the grid once, check every court per slot; B `FreeSlots` per court, then group in a map and sort; C group in the handler. Maps mentioned only in passing (random order, zero value for a missing key, `time.Time` as a key compares the zone pointer); full brief in 1-5b.
- [owner] Chose A. Why: fits how clubs work (opening hours are a club setting, so every court of a club has the same grid).
- [owner] Slots where every court is busy are left out. Why: no point sending empty information.

## 2026-12-18 — Task 1-5a: `availability.FreeCourts` (issue #25)

- [agent] `FreeCourts(schedule, date, []CourtBusy) → []SlotCourts`: the grid from `FreeSlots` without busy time, then for each slot the courts whose busy time does not overlap it, in the input order of courts; fully busy slots left out; no slots → empty non-nil list (for `[]` instead of `null` in JSON in 1-5b).
- [agent] Tests: table test in `Asia/Tbilisi` (court order 3, 1 kept; 09:00 busy on both → left out; 10:00 → only court 3; no courts; 08:00–22:30 → error). Property test in `Europe/Prague` (DST days included): a court is listed at a slot if and only if `FreeSlots` for that court alone has it; no empty slot; time order; only grid slots. 20 000 checks green.
- [agent] Own mistake caught before the commit: the first version of the test used a map keyed by `time.Time` and `==` on `Interval` — the trap from the brief. It passed only because all times came from the same `time.Date` call; rewritten with `Equal` (`sameSlot`).
- [agent] Mutation check, each fails a test: keep empty slots, ignore busy time, nil list, use the first court's busy time for all, reverse court order, check only the first minute of a slot. Throwaway `go run` demo (08:00–13:00, court 1 busy 09–11, court 2 10–11): `08 [1 2 3]`, `09 [2 3]`, `10 [3]`, `11 [1 2 3]`, `12 [1 2 3]`. `make vet test lint` green.

## 2026-12-18 — Task 1-5a: Codex review of PR #26

- [agent] Codex review (static), 5 findings, all real; the first two reproduced before fixing:
  1. Pre-existing bug in `FreeSlots` (task 1-1), inherited by `FreeCourts`: on the spring clock change a closing time in the skipped hour moves forward. Prague 2026-03-29, 00:30–02:30: 02:30 becomes 03:30 CEST, still exactly 2 real hours after 00:30 CET, so the span check passed and a slot ran 01:30 CET–03:30 CEST, past closing. The 1-1 test covered only hours that are wholly skipped (02:30–03:30). → `FreeSlots` checks that opening and closing resolve to the requested wall-clock time (`atWallClock`, expected value built in UTC, 24:00 = next day 00:00), else an error; case added to `TestFreeSlotsNonexistentHours`.
  2. A court id listed twice: one entry busy, one free → the court shown free (reproduced: `08:00 [7]`). Store ids are unique (primary key), so it is an input-contract gap. → error `court N is listed twice` (explicit failure rather than a silent merge).
  3. The property test checked membership only: extra, repeated or reordered ids passed. → unique ids in shuffled order (`rapid.Permutation`), each slot's ids compared in full with the expected list in input order.
  4. "DST days included" depended on the random seed, and the property test used the same `FreeSlots` grid as the code, so it could not catch finding 1. → fixed fall-back case `TestFreeCourtsFallBack` (Prague 2026-10-25, 02:00 happens twice; booking the first leaves the second free); comment now says a clock-change day "may be drawn".
  5. Non-nil empty result asserted only for nil courts. → case "every court busy all day" (quiz 1-5a, question 3).
- [agent] Mutation check, each fails a test: no wall-clock check, no duplicate check, extra id, repeated id, ids sorted instead of input order, nil when every court is busy. `make vet test lint` green, 20 000 property checks.

## 2026-12-18 — Task 1-5b brief: slots endpoint (issue #27)

- [agent] Brief: path wildcard `{id}` + `r.PathValue`, `strconv.ParseInt`; `r.URL.Query().Get` gives `""` when missing; `time.Parse` with the reference-time layout `2006-01-02` (not `%Y-%m-%d`); JSON struct tags ↔ pydantic aliases, `time.Time` as RFC 3339 with the club's offset; maps (↔ `dict`: zero value for a missing key, `v, ok`, writing to a nil map panics, random iteration order); errors → 400 / 404 (`errors.Is(err, store.ErrNotFound)`) / 500 with details only in the log.
- [owner] Handler dependency: option A, an interface in `httpapi` faked in tests. Why: that is how it is done in Go (interface declared where it is used).
- [owner] Response: courts with id and name inside each slot (option (a)), not ids plus a separate list. Why: no point in a slot with ids only.
- [owner] Date rules: missing date → error; a date before today → error; today → only slots not yet passed; forward: today + 6 days (Monday → Monday to Sunday).
- [agent] "Today" needs a clock and a way to fix it in tests (new concept): options A `now func() time.Time` parameter, B `Clock` interface, C a global swapped in tests. [owner] Chose A. [agent] Asked about the slot in progress (12:30, 12:00–13:00): [owner] hidden.
- [agent → owner] 1-5 split again: 1-5b endpoint without a date window, 1-5c date window and clock (issue #28). [owner] Agreed.

## 2026-12-18 — Task 1-5b: `GET /clubs/{id}/slots?date=` (issue #27)

- [agent] `httpapi.Catalog` interface (`GetClub`, `ListCourts`), `*store.Store` passed in `main`; handler `slots`: id must be a positive int64, `date` strict `YYYY-MM-DD` (missing, `18.12.2026`, `2026-1-5`, `2026-02-30` → 400), 3 s timeout for the DB queries, `ErrNotFound` → 404, any other error → 500 `{"error":"internal error"}` with the cause logged. Busy time empty for every court (no bookings until stage 2). Names joined through `map[int64]string`; order comes from the slices, the map is never ranged over. `respond.go`: `writeJSON`, `writeStatus` on top of it, `writeError` (`{"error": ...}`).
- [agent] A clock-change day where the hours do not exist gives 500 (club data, not the client's request).
- [agent] Tests through the real router (`PathValue` is set only by the mux), fake catalog: exact JSON for a 2-slot day with courts in `ListCourts` order, `"slots":[]` for a club without courts, 400 cases, 404, two 500 cases (cause in the log, not in the body), deadline on the DB context. Mutation check, each fails a test: no positive-id check, no `ErrNotFound` mapping, cause leaked in the 500 body, cause not logged, no timeout, nil slots list (`null`), wrong name lookup, wrong date.
- [agent] Real scenario on compose (`make up`, `make migrate`, two clubs and three courts inserted with psql): 15 slots 08:00–23:00 `+04:00` with three named courts; empty club → `"slots":[]`; no date, `2026-02-30`, `abc` → 400; unknown club → 404; POST → 405; `docker compose stop db` → 500 `internal error`, the log has `SQLSTATE 57P01`; after `start db` `/ready` 200. Test clubs left in the local compose DB for the owner's own curl.

## 2026-12-18 — Task 1-5b: Codex review of PR #29

- [agent] Codex review (static), 9 findings; the three about behaviour reproduced on the running service first:
  1. `date=9999-12-31` for a club closing at 24:00: the last slot ends in year 10000, `time.Time` cannot be encoded, and the 200 status was already sent → an empty 200 (reproduced, log `year outside of range [0,9999]`). → `writeJSON` encodes first, then writes; on an encoding error a generic 500 with the cause logged. Unreachable after 1-5c (7-day window), fixed anyway: it guards every endpoint.
  2. Historical offsets: `Asia/Tbilisi` on 1900-01-01 is +02:59:11, JSON shows `+02:59` (reproduced), 11 seconds off. Not fixed: past dates become 400 in 1-5c; noted in #28.
  3. `?date=2026-12-18&date=bogus` and `&date=%ZZ` gave 200: `Query().Get` takes the first value and drops a malformed pair (reproduced). → `url.ParseQuery` with its error checked, exactly one `date`, else 400.
  4. Deadline test checked only `GetClub` and only "some deadline". → the fake records both contexts; both deadlines must be `slotsTimeout` after the request (bounds from before and after the call). The agent's first version of this check measured from the wrong moment and failed; bounds fixed.
  5. The fake returned bare `ErrNotFound`, so `==` instead of `errors.Is` passed; ids passed to the store were not checked. → the fake wraps with `%w` like the store; 200 cases assert both queries ask about the path id.
  6. 400 body checked by substring; bad requests could reach the DB. → body decoded, `error` must be a non-empty string; zero catalog calls on every 400 (includes quiz 1-5b question 2: unknown club, no date).
  7. No test for a `FreeCourts` error. → Prague club opening at 02:30 on 2026-03-29 → generic 500, `does not exist` in the log.
  8. No method test. → POST → 405, `Allow: GET, HEAD`, no DB call.
  9. Quiz 1-5b question 3 quoted ~13% from one map traversal, but the rewritten loop runs once per slot. → wording fixed, no rate claimed.
- [agent] Mutation check, each fails a test: one per finding (encode after the header, `Query().Get`, `==`, wrong id to `ListCourts`, `ListCourts` without the deadline, 30 s timeout, 400 body not an object, DB asked before validation, `FreeCourts` error as 400, no method in the pattern) plus the 6 earlier ones. Real scenario after `make up`: the three reproductions now give 500 `internal error` (cause logged), 400, 400; a normal request 200. `make vet test lint` green.

## 2026-12-18 — Task 1-5c: date window (issue #28)

- Decisions were made at the 1-5b brief ([owner]): today in the club's zone, past date → 400, window today + 6, started and in-progress slots hidden, clock as `now func() time.Time`.
- [agent] Placement, not asked: the rules are pure functions in `availability` (`CheckDate`, `NotStarted`, `DaysAhead = 6`), next to the other slot logic; the handler reads the clock once per request and maps the two errors (`ErrDateInPast`, `ErrDateTooFarAway`) to 400. The window check needs the club's zone, so it runs after `GetClub` (a 400 that costs one query; format errors still cost none).
- [agent] Days are counted on the calendar: both dates moved to UTC midnight, where every day is 24 h, so a week with a clock change is not off by one. A slot is hidden when its start is not after now (12:00 exactly → the 12:00 slot is hidden).
- [agent] Tests: table tests for `CheckDate` (Batumi 01:30 = 21:30 UTC the day before: "today" is Batumi's; +6 / +7; 1900 and 9999 → 400, so the two Codex findings of PR #29 about extreme dates are now unreachable through the endpoint; a Prague week with the clock change) and `NotStarted` (before opening, 12:30, exactly 12:00, 11:59, the same moment given in UTC, empty non-nil list). Property test, 20 000 checks over five zones from UTC−5 to UTC+14: a date k days after the club's today (built with `AddDate`, not the code's counting) is accepted iff 0 ≤ k ≤ 6; `NotStarted` keeps exactly the slots that start after now. Handler cases with a fixed clock: past, +7, +6, Batumi-vs-UTC midnight both ways, slot in progress, all started → `[]`. The year-10000 encoding test moved to `respond_test.go` (`writeJSON` itself), since the endpoint can no longer reach it.
- [agent] Mutation check, each fails a test: today in UTC, window of 7, past allowed, in-progress slot shown, slot starting now shown, nil list, 24-hour periods instead of calendar days, handler skipping the window, skipping `NotStarted`, or calling `time.Now` instead of the clock.
- [agent] Found on the way: `.gitignore` had `testdata/rapid/`; a pattern with a slash in the middle is anchored to the repo root, so rapid's files in `internal/availability/testdata/rapid/` were never ignored (checked with `git check-ignore`). The journal entry of 1-1 said otherwise. → `**/testdata/rapid/`.
- [agent] Real scenario on the real clock (Batumi 16:02): yesterday → 400 `date is in the past`; today → 6 slots from 17:00 (16:00 in progress, hidden); today + 6 → 15 slots from 08:00; today + 7 → 400. `make vet test lint` green.

## 2026-12-18 — Task 1-5c: Codex review of PR #30

- [agent] Codex review (static): no defect in the window or the filter; 4 test gaps and 1 wrong comment, all low. Checked each with a mutation on the old tests first:
  1. A fixed clock cannot tell one reading from two: reading the clock again for `NotStarted` survived. → `TestSlotsClockReadOnce`: the clock gives 08:59:59 on the first call and 09:00 after; one call and the 09:00 slot are required.
  2. No club west of UTC in the handler tests: passing `date.In(zone)` to `FreeCourts` survived (for Los Angeles UTC midnight of the 18th is still the 17th). → Los Angeles case with the exact JSON.
  3. The `today + 6` case had no courts: a handler returning nothing for future dates survived. → courts added, exact JSON with both slots.
  4. The property test counts `NotStarted` results with the same predicate as the code: a duplicated slot instead of the next one is already caught by the table test (checked); not changed.
  5. The comment promised an exact day count, but `Time.Sub` saturates at ~292 years: 2026-12-18 → 9999-12-31 gave 106751 days (checked); the result was still right. → `CheckDate` compares dates instead of dividing: today and the date at UTC midnight, `day.Before(today)`, `day.After(today.AddDate(0, 0, 6))`; `daysBetween` removed.
- [agent] After the rewrite one mutation survived: local midnights plus six 24-hour steps. It is wrong only in autumn (the night of 25 October 2026 in Prague has 25 hours, so the 26th, today + 6, is rejected) and the tests had only the spring week. → autumn Prague case; the mutation now fails it. The journal entry of 1-5c above claimed "24-hour periods instead of calendar days" was caught; that was a different mutation (of the old division code).
- [agent] All 10 mutations of the window, the filter and the handler fail a test. `make vet test lint` green.

## 2026-12-24 — Stage 2 plan and task 2-1 brief: no double booking (issue #31)

- [agent → owner] Stage 2 split: 2-1 tables and the double-booking rule in the DB, 2-2 create a booking in `internal/store`, 2-3 invariant check (property-based + parallel requests), 2-4 bookings in `GET /slots`, 2-5 `POST` booking, 2-6 idempotency key, 2-7 cancel.
- [agent] Brief: check-then-insert is a race, and a lock inside one process does not help with several copies of the service. Options: A `SELECT … FOR UPDATE` on the court row, B `UNIQUE (court_id, starts_at)`, C exclusion constraint on court + time range. Checked on PostgreSQL 19: B accepts 10:30–11:30 next to 10:00–11:00, C rejects it (23P01) and accepts back-to-back time. Recommended C.
- [owner] Asked how A locks two slots of one court, and whether others are then blocked from the court at any time. [agent] A slot has no row, so the lock is on the court row and one lock covers any number of slots; it lasts until `COMMIT`, others wait and are not refused.
- [owner] What a booking is: several hours in a row in one booking, ideally on two courts of one club at once.
- [owner] Chose C. Why: all checks are in the database, no need to check in code. [agent → owner] Two tables: `bookings` and `booking_courts`, one row per court.
- [owner] Cancelling marks the booking, rows stay. [owner] Own proposal instead of the agent's `cancelled_at`: a `status` column plus `updated_at`. It also fits stage 4 (held, expired).

## 2026-12-24 — Task 2-1: bookings tables (issue #31)

- [agent] Migration `000002_create_bookings`. The exclusion constraint sees only its own table, so `status` is copied to `booking_courts` and kept equal by a composite foreign key with `ON UPDATE CASCADE`: cancelling is one `UPDATE` of `bookings`. `club_id` is copied the same way, and a second composite foreign key makes the DB reject a court of another club.
- [agent] Decisions not in the brief: `btree_gist` extension (needed for `court_id WITH =`); end after start (an empty range overlaps nothing and would slip past the constraint); whole hours; the constraint skips only `cancelled`, so a future status occupies the court unless the constraint is changed (stage 4: `expired`). `updated_at` is not automatic: every `UPDATE` must set it.
- [agent] Not checked by the DB: opening hours and the slot grid, a booking without courts, the same time on all courts of a booking (code, 2-2). "Who booked" has no column yet: decided before 2-5.
- [agent] Tests with plain SQL on a real PostgreSQL: 10 cases against a 10:00–12:00 booking, a court of another club, cancelling a two-court booking frees both courts and it cannot be confirmed again once the time is resold. Mutation check, each fails a test: no `WHERE`, no court, closed range, start only, foreign key without the club, no cascade, no end check, no whole-hours check.
- [agent] Real scenario on the compose DB: up → version 2, down 1 → version 1, up; two courts booked 10–12, then 11–12 on court 2 → 23P01; first cancelled → both rows `cancelled`, the second booking goes in (rolled back afterwards). `/ready` 200. `make vet test lint` green.

## 2026-12-24 — Task 2-1: Codex review of PR #32

- [agent] Codex review, 1 finding, real, reproduced with a failing test first: the whole-hours check cast the duration to `bigint`, which rounds, so 1 h 0.4 s passed and would then block a booking starting right after. → the exact `numeric` value is checked, no cast; test case added. The same cast in `clubs_whole_slots` is safe: `clubs_whole_minutes` rejects seconds there.
- [agent] The migration file was edited, not followed by `000003`: it is not merged; the local compose DB was rolled back and migrated again.

## 2026-12-24 — Task 2-1: owner's diff review of PR #32

- [owner] Cancelling is final: a cancelled booking is never restored, a new one is made instead. So `updated_at` of a cancelled booking is its cancellation time. [agent] The DB does not enforce this yet; 2-7 must update only `WHERE status = 'confirmed'`, so a repeated cancel changes nothing.
- [owner] Asked whether `UNIQUE (id, club_id, status)` and `club_id` in `booking_courts` are redundant. [agent] Both are redundant as data and needed for the checks: a foreign key must reference exactly a unique set of columns, and one `club_id` checked by two foreign keys keeps the court and the booking in one club. Kept; the comments in the migration now say so.

## 2026-12-24 — Task 2-2 brief: create a booking (issue #33)

- [agent] Brief: a booking is two inserts, so a transaction is needed (↔ `with session.begin():` in SQLAlchemy); Go has no exceptions, the rollback must be arranged for every `return err`. Options: A by hand (`Begin`, `defer Rollback`, `Commit`), B `pgx.BeginFunc`, C one SQL query with `WITH`. Recommended B.
- [owner] Chose A. Why: wants to see what it looks like.
- [agent → owner] Opening hours, slot grid and date window become a separate task 2-2b (pure function), before `POST`. [owner] Agreed.

## 2026-12-24 — Task 2-2: `store.CreateBooking` (issue #33)

- [agent] `CreateBooking(ctx, clubID, courtID, start, end)` returns the booking id. DB errors become ours by constraint name: `booking_courts_no_overlap` → `ErrTimeTaken`; unknown club, unknown court, court of another club → `ErrNotFound`; anything else is returned as it is, wrapped.
- [agent] Tests on a real PostgreSQL: the written rows; five refusals, each also checks that no row stays in `bookings` and no connection is held from the pool. Mutation check, each fails a test: no rollback, no commit, first insert outside the transaction, each of the three error mappings removed, wrong start time.
- [agent] Real scenario on the compose DB (throwaway program): 10–12 booked, 11–12 → time taken, 12–13 booked, unknown court → not found.
- [agent] **Finding, not fixed here:** 20 parallel requests for the same time, 30 rounds: exactly one booking in every round, so the rule holds, but some losers get `40P01 deadlock detected` instead of `ErrTimeTaken` (19 of 600), and the 30 rounds took 18 s. With an exclusion constraint PostgreSQL inserts the row first and checks for conflicts after, so two transactions can wait for each other until `deadlock_timeout` (1 s). The 2-1 brief did not mention this. Measured with the test container, counts by result, successes per round, time: as is `RACE map[40P01:19 ErrTimeTaken:551 ok:30] map[1:30] 18.187406792s`; court row locked first (`FOR NO KEY UPDATE`) `RACE map[ErrTimeTaken:570 ok:30] map[1:30] 356.062792ms`. The choice of a fix belongs to 2-3 (parallel requests), before `POST`.

## 2026-12-24 — Task 2-2: Codex review of PR #34

- [agent] Codex review, 2 findings:
  1. Real, reproduced with a failing test first: a court of another club that is busy at that time gave `ErrTimeTaken` instead of `ErrNotFound`, because PostgreSQL checks the exclusion constraint before the foreign key. → the insert takes the court from `courts` by id and club (`INSERT … SELECT`); no row → `ErrNotFound`. The mapping of `booking_courts_court_fk` is removed; the foreign key stays as the DB's own guard.
  2. Real, not fixed: with a cancelled request the rollback cannot be sent, so pgx closes the connection instead of returning it to the pool. The data is safe (the server rolls back), the cost is one reconnect; a separate cleanup context is not worth the extra code now. The comment says what happens.
- [agent] Mutation check of the new code, each fails a test: no club filter, no check for zero rows, no rollback.

## 2026-12-24 — Task 2-3 brief: parallel bookings (issue #35)

- [agent] Brief: goroutine ↔ `asyncio.gather`, `sync.WaitGroup`, one slice cell per goroutine, `go test -race`; goroutines run at the same time on several cores, not only between `await`s. Options against the deadlocks found in 2-2, measured (30 rounds of 20 parallel requests for one time): as is 19 s and 19 deadlocks; A lock the court row first 0.35 s, none; B retry on deadlock not finished in 2 minutes; C report a deadlock as "time taken", as slow as now. For different times on one court: as is 0.09 s, A 0.28 s. Recommended A.
- [owner] Chose A. Why: it is the one that solves the deadlocks, at the price of some extra time in the normal case.

## 2026-12-24 — Task 2-3: court lock and parallel tests (issue #35)

- [agent] `CreateBooking` first runs `SELECT … FROM courts WHERE id AND club_id FOR NO KEY UPDATE`. The same query answers "no such court in this club", so the `INSERT … SELECT` of 2-2 and the mapping of the club foreign key are gone. `NO KEY`: foreign key checks of other inserts do not wait for it.
- [agent] The lock is not the guarantee: the code does not check for overlaps, the constraint does. With the constraint weakened and the lock kept, all 20 parallel requests are booked.
- [agent] Tests: 10 rounds of 20 parallel requests (one booking, 19 `ErrTimeTaken`, no other errors); property test, 2–12 random requests on two courts at once (the DB holds exactly the accepted ones, no overlaps, every refused one overlaps an accepted one); a held court row makes `CreateBooking` wait, another court does not. Store tests repeated 8 times with `-race`, green.
- [agent] The last test was added after a mutation check: without the lock the 20-request test failed only 3 times out of 4, deadlocks do not happen in every run. The new test failed 5 out of 5. Other mutations, each fails a test: no club filter, all courts of the club locked, no rollback (the run hangs until its timeout), no `wg.Wait()` (every request looks booked), weakened constraint.
- [agent] Real scenario on the compose DB: 30 rounds of 20 parallel requests, each round 1 booked and 19 "time taken", 0.44 s in total.

## 2026-12-24 — Task 2-3: Codex review of PR #36

- [agent] Codex review: no defect in the lock; 2 findings about the tests, both real and fixed:
  1. The property test took "overlaps" for "is the same": a booking stored an hour longer than asked could pass. → accepted requests must not overlap each other and each must have its exact row in the DB.
  2. If the code locked every court of the club, the "other court" call would wait for a row the test itself holds and hang until the global timeout. → that call has its own 5 s deadline.
- [agent] Mutation check, each fails a test: a booking stored an hour longer, all courts of the club locked (now fails after the deadline instead of hanging), no lock.

## 2026-12-24 — Task 2-2b brief: the time of a booking (issue #37)

- [agent] Brief: one source of truth, `GET /slots` and `POST` must follow the same rules. Options for the check: A look the time up in the grid of `FreeSlots`, B separate conditions (after opening, before closing, whole hours from opening). Options for the input: A start and number of hours, B start and end. Recommended A and A, 3 hours at most.
- [owner] Check: A. Why: looks simpler. [owner] Input: A. Why: we compute the end ourselves anyway.
- [owner] At most 3 hours per booking for now. Why: hard to imagine someone booking the whole day, but in theory it can happen and would paralyse the day.
- [agent] Known gap: two bookings in a row get around the limit; it can be closed only when bookings have an owner.

## 2026-12-24 — Task 2-2b: `availability.BookingTime` (issue #37)

- [agent] `BookingTime(schedule, start, hours, now)` returns the interval for `store.CreateBooking`. Client's mistakes have their own errors: 1 to 3 hours, already started, no slot starts at this time, ends after closing, plus the two of `CheckDate`; any other error means a bad schedule on that date. The start is moved to the club's zone first, so its date is the club's date.
- [agent] Tests: 18 table cases, start exactly now, a start whose UTC date differs from the club's, bad schedules. Property test, 20 000 checks over four zones and all days of 2026: accepted if and only if the booking is 1 to 3 hours long and each hour is a slot that `FreeCourts` + `NotStarted` show within the window at that moment.
- [agent] Mutation check: 10 mutations fail a test. "Date not in the club's zone" survived at first: the UTC case in the table had the same date in both zones, and the property test always gave the start in the club's zone. → the Los Angeles test and a random client's zone. `==` instead of `Equal` survives and is harmless here: both times are already in the same zone.
- [agent] Real scenario on the compose DB, `BookingTime` then `CreateBooking`: tomorrow 10:00 for 2 h booked, 11:00 → time taken, 12:00 for 3 h booked; 03:00, 10:30, 22:00 for 2 h, 4 h, today 08:00, yesterday, a week ahead each refused with its own error.

## 2026-12-24 — Task 2-4 brief: bookings in `GET /slots` (issue #39)

- [agent] Brief: an index and `EXPLAIN ANALYZE`; PostgreSQL uses an index only if the condition is written the way the index is. Options for "bookings of the day", measured on a throwaway DB with 233,600 bookings (20 clubs, 80 courts, a year; one run each, data in memory): A plain comparisons, 5.3 ms, 2409 pages, the whole table; B `tstzrange && tstzrange` over the club's courts, 0.07 ms, 47 pages, the index of `booking_courts_no_overlap`; C comparisons with a new index `(club_id, starts_at)`, 0.84 ms, 1077 pages. Recommended B.
- [owner] Chose B. Why: the index already exists and it works faster.

## 2026-12-24 — Task 2-4: `store.ListBusy` (issue #39)

- [agent] `ListBusy(ctx, clubID, during)` returns booked time by court id, one query for the whole club, cancelled bookings left out. `GET /slots` asks for the club's calendar day and passes the result to `FreeCourts`, which did not change since 1-5a. `Catalog` has a third method.
- [agent] The day runs from midnight to midnight in the club's zone, built from the calendar and not as 24 hours: a clock-change day has 23 or 25.
- [agent] Tests: `ListBusy` on a real PostgreSQL (bookings touching the interval from both sides are out, partly inside are in, cancelled and another club's are out, time order); handler with booked courts, a failing query, the exact day asked for in Batumi, Los Angeles and on both Prague clock changes. The tests that count queries expect 3 instead of 2. Mutation check: 11 mutations, each fails a test.
- [agent] Real scenario with `curl` on the compose service, two courts, 08:00–12:00: court 1 booked 9–11 and court 2 booked 10–11 → 09:00 shows only court 2, 10:00 is gone; first booking cancelled → court 1 is back at 09:00 and 10:00.

## 2026-12-24 — Task 2-4: Codex review of PR #40

- [agent] Codex review, 1 finding, real, reproduced: the day was asked for from midnight to midnight, but in some zones the clock changes at midnight and that moment does not exist. `America/Santiago`, 2026-09-05: `time.Date` gave 23:00 as the end of the day, so a booking at 23:00 was not read and its court looked free in a 22:30–23:30 slot (the double booking itself was still impossible). Batumi has no clock changes. → bookings are asked for the club's working hours: new `Schedule.OpenHours`, taken out of `FreeSlots`, which now uses it too; `clubDay` is gone.
- [agent] Refactoring check: old and new `FreeSlots` compared on the same inputs, six zones, every day of 2026, wrong hours included: 1314000 inputs, 1000899 of them errors, no difference. The test of the asked interval now has the Santiago case. Mutation check: a wrong date and a wrong interval each fail a test; ignoring the error of `OpenHours` survives and is harmless, because `FreeCourts` then returns the same error and the answer is the same 500. Real scenario repeated with `curl`, club 20:00–24:00, last hour booked and cancelled.

## 2026-12-25 — Task 2-5 brief: who books (issue #41)

- [agent] Brief: identification (who you say you are), authentication (proof, 401), authorization (are you allowed, 403); ↔ `Depends(get_current_user)` in FastAPI, in Go a plain function called by the handler. Options: A `X-User-ID` header taken on trust, with a `users` table; B `Authorization: Bearer`, a hash of the token in the DB; C name and phone in the request body, no users. Recommended A.
- [owner] Chose A for now. Why: in general for proper authorization, but if we move to Bearer later, a simplified version is fine now. [agent] The move is issue #42, at the latest before stage 8 (AWS).
- [agent → owner] 2-5 split: 2-5a who booked in the DB and in `CreateBooking`, 2-5b the `POST` endpoint, which also reads the header.
- [owner] Allowed deleting test bookings from the local DB before the migration. [agent] There were none.

## 2026-12-25 — Task 2-5a: `bookings.user_id` (issue #41)

- [agent] Migration `000003`: `users` (name only) and a required `bookings.user_id` with a foreign key. No default, so on a table with bookings the migration fails and changes nothing (checked on a throwaway DB): nobody knows whose they are.
- [agent] Decisions not in the brief: `CreateBooking` takes a struct `NewBooking` (a sixth parameter would make three ids in a row, easy to swap); an unknown user is its own error `ErrUnknownUser`, found by the name of the violated foreign key, without an extra query. No index on `user_id` yet: no query searches by it.
- [agent] Tests: the stored user, an unknown user refused with no rows left, a booking without a user rejected by the DB. Mutation check, 5 mutations, each fails a test: wrong user stored, each of the two error mappings removed, no foreign key, optional `user_id`.
- [agent] Real scenario on the compose DB: migration up, down, up; Anna books 2 hours, Boris the same time → time taken, user 999999 → unknown user; the booking row has Anna's id. Users Anna and Boris left in the local DB for 2-5b, the booking deleted. `make vet test lint` green.
- [agent] Codex review of PR #43: no findings.

## 2026-12-25 — Task 2-5b brief: `POST /clubs/{id}/bookings` (issue #44)

- [agent] Brief: `encoding/json` only fills a struct (↔ pydantic, which also checks): a missing field is a zero value, an unknown one is dropped, the size is not limited. Options: A as it is plus a size limit, B strict by hand (unknown fields refused, required fields checked), C `go-playground/validator`. Recommended B.
- [owner] Chose B. Why: to see how the fields are handled.
- [owner] A booking against the club's rules is 400, not 422. Why: errors must be uniform (`GET /slots` already answers 400 for a past date).
- [agent → owner] Other codes, no objection: 401 no or unknown user, 404 no such club or court, 409 time taken, 500 otherwise.

## 2026-12-25 — Task 2-5b: `POST /clubs/{id}/bookings` (issue #44)

- [agent] The body's fields are pointers: `nil` = not sent, so it differs from a sent 0. `start` is read as text and parsed by hand for a clear error; Go's own decoding errors name Go types and are replaced. A second JSON value after the first is refused, the limit is 4 KiB.
- [agent] `requestUser` is the only place that reads `X-User-ID`; the Bearer token (issue #42) replaces it. The user is not looked up beforehand: an unknown one comes out of `CreateBooking`, after the checks of the body and the time.
- [agent] `Storage` in the router joins the two interfaces `Catalog` and `Bookings`; each handler still sees only its own.
- [agent] Tests through the real router: the answer and what was booked (also for a start given in UTC), 23 refusals with their text and number of queries, 6 database outcomes (the cause of a 500 only in the log). Own mistake caught before the commit: the check of the logged cause had a condition that was never true. Mutation check: 22 mutations, each fails a test.
- [agent] Real scenario with `curl` on the compose service: Anna books court 1 for 10–12 → 201 and the court is gone from 10:00 and 11:00 in `GET /slots`; Boris 11–13 → 409; every refusal of the brief gives its code; 20 parallel requests for one time → one 201, 19 × 409; DB stopped → 500 `internal error`, the cause in the log. Test bookings deleted. `make vet test lint` green.

## 2026-12-25 — Task 2-5b: Codex review of PR #45

- [agent] Codex review, 3 findings, all real, each reproduced on the running service first:
  1. A client that sends the headers and half of the body held the connection and the handler (still open after 25 s): the size limit counts bytes, not time. → `ReadTimeout` 10 s on the server; now the answer comes after 10 s and the connection is closed. Checked by hand only, no automatic test.
  2. `encoding/json` ignores the case of names even in strict mode: `court_id: 1` with `COURT_ID: 2` booked court 2. → `encoding/json/v2` (standard library): names are exact and a field given twice is an error.
  3. A good object followed by more than 4 KiB of spaces got "must be one JSON object". → "the body is too large"; `UnmarshalRead` of v2 reads the body to the end by itself, so the separate check of the tail is gone.
- [agent] Mutation check of the new code, 7 mutations, each fails a test (one of them, a wrong user id, did not compile in the first round). Real scenario repeated: the three cases above, 201 and 409.

## 2026-12-25 — Task 2-5b: names in the answer

- [owner] Asked whether the client should get the names of the court and the club, not only ids. [agent] The court's name is already in `GET /slots`, which the client reads before booking; the club's name is nowhere, there is no list of clubs. A future "my bookings" will need names, because its client comes without `GET /slots`.
- [agent → owner] `POST` keeps ids only; `GET /clubs` is a separate task after 2-7 (issue #46). [owner] It should also have the address and a point on the map.

## 2026-12-25 — Stage 2 plan: own bookings before cancelling (issue #47)

- [owner] Asked, on quiz question 3 of 2-5b, whether Anna can look at the list of her bookings. [agent] Not yet, and the plan had a gap: cancelling needs the booking id, and after a lost answer there is nowhere to get it. The list does not replace the key: a repeat is often sent by a program, and from stage 3 ("any 2 free courts") a repeat would book two more courts.
- [agent → owner] New task 2-6b, `GET /bookings`, after 2-6 and before 2-7.

## 2026-12-25 — Task 2-6 brief: idempotency key (issue #48)

- [agent] Brief: a repeat of an idempotent request changes nothing; for `POST` the client marks its intention with a key, the same in a repeat. Checking for the key before the insert is the same race as double booking, so the database decides, with `UNIQUE`. Options: A a column in `bookings`; B a separate table with the stored answer, as Stripe does; C no key, the same person, court and time is a repeat. Recommended A and a required key.
- [owner] Chose A. Why: no point in complicating the mechanics here.
- [owner] The key is required. Why: no reason to leave a hole on purpose; people will book through an interface, hardly with `curl`.
- [agent → owner] No objection: a repeat gets the same 201; the same key for another booking is 400; the key belongs to the user; a refused request does not take the key.

## 2026-12-25 — Task 2-6: `Idempotency-Key` (issue #48)

- [agent] Migration `000004`: `bookings.idempotency_key uuid NOT NULL`, `UNIQUE (user_id, idempotency_key)`. The same `INSERT` stores the booking and the key. `uuid` is in Go's standard library, no dependency.
- [agent] The handler looks the key up twice: before the club's rules (a repeat sent after the booking has started must get the booking, not "already started") and after `ErrKeyUsed`, when the same request came in parallel. The price is one more query in every `POST`.
- [agent] The all-zero UUID is refused: a client that forgot to make a key could send it every time.
- [agent] Tests: parallel requests with one key for two courts (one booking); the property test now draws keys from a small set (no two bookings with one key, every "repeat" has a stored original); a refusal leaves the key free, equal keys of two users; handler: repeat, repeat after the start, parallel repeat, another club, court, start or length. Mutation check, 16 mutations, each fails a test.
- [agent] Real scenario with `curl`: the same request twice → the same booking; the same key for another time → 400; a new key for the same time → 409; the connection closed before reading the answer, then a retry → the booking made the first time; 20 parallel requests with one key → 20 equal answers, one booking. Test bookings deleted. `make vet test lint` green.

## 2026-12-25 — Task 2-6: Codex review of PR #49

- [agent] Codex review, 3 findings:
  1. Real, fixed: the migration failed on a table with bookings. For `user_id` (2-5a) that is right, nobody knows whose they are; a key is only a random number, so old bookings get one each, then the default is dropped. Checked on a throwaway DB with two bookings; a test and a mutation check that a new booking must bring its key.
  2. Real, not fixed: the first request is still being stored, the slot starts, and a repeat at that moment gets "already started" instead of the booking. Nothing is booked twice and the next repeat gets the booking. A second look-up would only narrow the window: the first request may still be unfinished.
  3. Real, not fixed: a used key sent for a club that does not exist gets 404, not 400. Both are errors of the client and both are true, nothing is booked.

## 2026-12-25 — Task 2-6b brief: own bookings (issue #47)

- [agent] Brief: an index on several columns serves a search by its first column, like a phone book sorted by surname, then by name. Own mistake in the issue: it said a new index on `user_id` is needed, but `UNIQUE (user_id, idempotency_key)` of 2-6 is already one. Measured on a throwaway DB, 204,400 bookings of 2000 users, one run each: with it 1.0 ms and 521 pages, without it 5.7 ms and 2942 pages. Options for what to show: A only upcoming, B upcoming and history by a parameter, C everything. Recommended A.
- [owner] Chose A. Why: no sense in showing old bookings at once. History can come later as a separate request or a filter here, behind a "History" button in the interface.
- [agent → owner] No objection: a running booking is shown until it ends, the nearest first, no bookings is an empty list, an unknown user is 401 as in `POST`.

## 2026-12-25 — Task 2-6b: `GET /bookings` (issue #47)

- [agent] `store.ListUserBookings`: one query with JOINs for the names (no N+1). "No bookings" and "no such user" look the same to it, so only for an empty list a second query asks `users`.
- [agent] For stage 3: a booking of several courts would come out as several entries with one id; the answer will need a list of courts then.
- [agent] Tests: bookings over, ending exactly now, running, future in two clubs with different time zones, cancelled, another user's; the handler's exact JSON with each club's own time. Mutation check, 14 mutations, each fails a test.
- [agent] Real scenario with `curl`: an empty list; Anna's two bookings in time order, Boris sees only his; one cancelled with SQL → gone from the list; no header and user 999 → 401. Test bookings deleted. `make vet test lint` green.

## 2026-12-25 — Task 2-6b: Codex review of PR #50

- [agent] Codex review, 1 finding, real, fixed: `GET /bookings` has one URL for all users and nothing told caches not to keep the answer, so a proxy or a browser could give one user's bookings to another. → `Cache-Control: no-store` on every answer, errors included; checked by a test, a mutation and `curl`.

## 2026-12-25 — Task 2-7 brief: cancel a booking (issue #51)

- [agent] Brief: read, check, then update is a race; all conditions go inside one `UPDATE … WHERE`, and the number of changed rows says whether it worked. Options for the deadline: A until the start, B some hours before, C until the end. Options for the request: `POST /bookings/{id}/cancel` or `DELETE`. Recommended A and `POST`.
- [owner] Chose B, not the agent's A: up to 1 hour before the start, later not. Why: it is logical, though it depends on whether there is a prepayment.
- [owner] `POST …/cancel`. Why: looks more logical.
- [agent → owner] No objection: a repeat gets 200 and the same booking; somebody else's booking is 404, like a missing one; too late is 409; `status` in the answer to `POST` of a booking.

## 2026-12-25 — Task 2-7: `POST /bookings/{id}/cancel` (issue #51)

- [agent] `store.CancelBooking`: one `UPDATE` with the owner, the status and the deadline in `WHERE`; then the booking is read for the answer, and if nothing was changed, for the reason. Two queries without a transaction are enough because cancelling is final (owner, 2-1). The court gets the status from the foreign key.
- [agent] Exactly 1 hour before the start is still allowed. The hour is a constant, `availability.CancelBefore`, the same for all clubs.
- [agent] **Consequence for the owner to decide:** a booking made less than an hour before its start cannot be cancelled at all, not even a minute after a wrong click.
- [agent] A late repeat of the original `POST` for a cancelled booking still gets 201, but with `"status": "cancelled"`.
- [agent] The query and the reading of a row are shared with `GET /bookings` now (`selectUserBooking`, `scanUserBooking`).
- [agent] Tests: refusals leave the booking unchanged, the limit to the second, a repeat does not touch `updated_at`, the time can be booked again; 10 parallel cancels with 10 bookings of the same time, 10 rounds: all cancels succeed, at most one booking, no deadlocks (repeated 8 times with `-race`). Mutation check, 15 mutations: one survived at first (a repeat in time rewrote `updated_at`), the test was extended; now each fails a test.
- [agent] Real scenario with `curl`: Boris cannot cancel Anna's booking (404), Anna can, twice; the court is back in `GET /slots` and Boris books it; at 12:02 a booking for 13:00 cannot be cancelled (409), one for 14:00 can. Test bookings deleted. `make vet test lint` green.
- [agent] Codex review of PR #52: no findings.
- [owner] A booking made less than an hour before its start stays impossible to cancel, no exception for a wrong click. [agent] To be looked at again in stage 4, together with payment and refunds.

## 2026-12-25 — Task 2-8 brief: list of clubs (issue #46)

- [agent] Brief: `NULL` in the database ↔ `nil` in a Go pointer ↔ `null` in JSON. Storing the point: A two number columns; B PostGIS; C the built-in `point` type.
- [agent → owner] A. [owner] Why: a "nearest clubs" option is not planned for now, the client only makes a Google Maps link from the coordinates.
- [agent → owner] Address and point are optional. [owner] Important information, but the service works without it. Latitude and longitude only together.
- [owner] This is task 2-8, stage 2 is closed after it. [agent] Defaults, no objection: ordered by name, no pages, no `X-User-ID`.

## 2026-12-25 — Task 2-8: `GET /clubs` (issue #46)

- [agent] Migration `000005`: `address`, `latitude`, `longitude` with range checks; `clubs_point_both_or_none` refuses half a point. `GetClub` and the new `ListClubs` share one list of columns and one `scanClub`.
- [agent] One club with a bad time zone fails the whole list with 500, like `GET /bookings`: a club that silently disappears would be harder to notice. The old test that makes such clubs now deletes them, because the test database is shared.
- [agent] Checks: 16 mutations, each fails a test. A run with `-count=3` found a bug in my own test (it also counted its clubs from the previous run), fixed. Real scenario: migration up, down, up; `curl /clubs` without places and with a full one; half a point refused by the database; `POST /clubs` → 405; `GET /slots` still answers. The test club is deleted. `make vet test lint` green.
- [agent] Codex review of PR #53: no findings.
- [agent → owner] A club with a bad time zone keeps failing the whole list with 500.

## 2026-12-25 — Stage 3 plan and task 3-1 brief: several courts at once (issue #54)

- [agent → owner] Plan of stage 3: 3-1 `CreateBooking` for several courts, all or none; 3-2 the list of courts in `POST` and in the answers; 3-3 "any N free courts"; 3-4 the nearest time when N courts are free. [owner] The plan is fine.
- [agent] Brief: two bookings lock the same courts in a different order and wait for each other, a deadlock (↔ two `asyncio.Lock` taken in a different order). Options: A lock the courts always by ascending id; B lock the club row; C no lock, retry on `40P01`. Recommended A.
- [owner] Chose A. Why: a reasonable way around the deadlock.

## 2026-12-25 — Task 3-1: `CreateBooking` for several courts (issue #54)

- [agent] `NewBooking.CourtIDs` instead of `CourtID`. One `SELECT … ORDER BY id FOR NO KEY UPDATE` locks all the courts, one `INSERT … SELECT unnest(…)` stores them. Fewer rows locked than asked for means the club does not have one of the courts.
- [agent] Decision not in the brief: an empty list and a repeated court are refused with `ErrBadCourts`. The database would accept a booking without courts.
- [agent] HTTP still books one court. For 3-2: `BookingByKey`, `GET /bookings` and cancelling still read a booking as one court.
- [agent] Tests: two courts asked in both orders by 20 parallel requests; the property test now draws 1–3 of 4 courts in random order; refusals leave no rows; while the smallest court is held by somebody else, the next one stays unlocked.
- [agent] Mutation check, 10 mutations. "No `ORDER BY`" survived at first: without statistics PostgreSQL reads the test table by the index, which happens to be in id order. The local DB reads it row by row, where nothing promises the order. → `ANALYZE` in the test; now each fails a test, this one 3 times out of 3.
- [agent] Real scenario on the compose DB: Anna books courts 1 and 2, Boris is refused 3 and 2, court 3 stays free; 30 rounds of 20 parallel requests for two courts in both orders: 30 booked, 570 "time taken", no other errors, 0.35 s. `curl`: one court, its repeat and a conflict answer as before. Test rows deleted. `make vet test lint` green.
- [agent] Codex review of PR #55, 1 finding, about a test, fixed: `TestCreateBookingLocksInOrder` took any session waiting for a lock for its own booking and could look at the second court too early. → it waits for the session blocked by its own transaction (`pg_blocking_pids`). Without `ORDER BY` and with `DESC` it still fails.

## 2026-12-25 — Task 3-2a brief: all courts of a booking (issue #56)

- [agent → owner] 3-2 split: 3-2a the answers of `GET /bookings` and cancel, 3-2b the list of courts in `POST`.
- [agent] Brief: a JOIN gives a row per court, not per booking. Options: A put the rows together in Go (↔ `itertools.groupby`); B in SQL, `GROUP BY` + `array_agg`; C a second query for the courts. Recommended B.
- [owner] Asked whether the client could put the rows together. [agent] It could, but every client would repeat it, one booking would look like two, and cancel returns one booking.
- [owner] Chose B, group in the database. Why: less code.
- [agent → owner] `court` is replaced by the list `courts`, also for one court; the API has no clients yet.

## 2026-12-25 — Task 3-2a: `courts` in `GET /bookings` and cancel (issue #56)

- [agent] `UserBooking.Courts` instead of `CourtID` and `CourtName`; both queries share `selectUserBooking` and the new `groupUserBooking`. Ids and names come as two arrays in one order, by court id.
- [agent] Tests: a booking of two courts is one entry, with names whose order differs from the order of ids; cancelling returns and frees both courts.
- [agent] Mutation check, 8 mutations, 7 fail a test. The one that survives: no `ORDER BY` in the array of names only. PostgreSQL sorts the rows for the first array and the second gets them sorted too; as far as I know this is not promised, so both keep their `ORDER BY`.
- [agent] Real scenario with `curl` on the compose service (the second court added with SQL, `POST` takes one until 3-2b): one entry with two courts, only court 3 free in `GET /slots`; after the cancel all three are free and the list is empty. Test booking deleted. `make vet test lint` green.
- [agent] Codex review of PR #57: no findings.

## 2026-12-25 — Task 3-2b brief: a list of courts in `POST` (issue #58)

- [agent] Brief: a repeat by `Idempotency-Key` now compares lists; Go has no built-in set (↔ `set(a) == set(b)`), slices are sorted and compared with `slices.Equal`. Options: A the order of courts does not matter; B the lists must match exactly. Recommended A.
- [owner] Chose A. Why: the meaning is the same; what matters is that all the other parameters match, the time for example.
- [owner] No limit on the number of courts, all of them can be booked. [agent] The other option was at most 4; the limit of 3 hours stays.
- [agent → owner] No objection: `court_ids` replaces `court_id`; an empty list or a repeated court is 400, a court not in the club 404, one busy court 409 for the whole request, without saying which one.

## 2026-12-25 — Task 3-2b: `court_ids` in `POST` (issue #58)

- [agent] The courts are sorted once, when the body is read; `BookingByKey` returns them by id too, so both lists are compared as they are. The answer has the courts by id, not in the order of the request.
- [agent] Found on the way: for a wrong element of the list the error named the field "0" (the last part of the path `/court_ids/0`). Now it names `court_ids`.
- [agent] Tests: courts out of order, a repeat, another court and fewer courts with the same key, null, an empty list, a court twice, not a list, a text in the list. Mutation check, 10 mutations, each fails a test.
- [agent] Real scenario with `curl` on the compose service: Anna books `[2, 1]`, a repeat with `[1, 2]` gets the same booking, the same key with other courts or another time 400; Boris `[3, 2]` 409 and court 3 stays free; 20 parallel requests for all three courts in both orders: one 201, 19 × 409. Test bookings deleted. `make vet test lint` green.

## 2026-12-25 — Task 3-2b: Codex review of PR #59

- [agent] Codex review, 2 findings:
  1. Real, fixed: `[7, null]` was read as `[7, 0]` and got 404 instead of 400. → ids must be positive, as the club id already must. A test, 2 mutations and `curl`.
  2. Real, not fixed: the body limit of 4 KiB is also a limit on the number of courts, against "no limit" in the brief. It still leaves room for hundreds of courts, and no club has that many.

## 2026-12-25 — Stage 3 closed: 3-3 dropped, 3-4 postponed

- [agent] 3-3 brief, "any N free courts": the server looks for free courts and books them, and somebody can come in between. Options: A lock all courts of the club, then choose; B choose without a lock and retry; C `SKIP LOCKED` (does not fit: a court is locked as a whole, not its time). Recommended A, the first courts by id.
- [owner] Chose A at first, then dropped the whole mode: a person always chooses the courts. Why: the server does not know whether any courts will do; a tournament needs neighbouring ones, in a big club people would have to run between them, and ids say nothing about where the courts are.
- [agent] 3-4 brief, the nearest time when N courts are free for some hours in a row: a separate request, or in the 409 answer, or a filter in `GET /slots`.
- [owner] Asked what it is for. [agent] Of little use now: a client that shows `GET /slots` as a grid of courts and hours makes it visible, and it made more sense together with 3-3. Proposed to postpone it to the Telegram bot.
- [owner] Agreed, it is superfluous; stage 3 is closed.

## 2026-12-25 — Stage 4 plan and task 4-1 brief: hold a court (issue #61)

- [agent → owner] Plan of stage 4: 4-1 hold, 4-2 background worker, 4-3 price, 4-4 create a Stripe payment, 4-5 webhook, 4-6 the race "paid at the moment of expiry", 4-7 cancel and refund. Graceful shutdown (issue #18) moves from stage 7 to 4-2: the worker has to stop anyway.
- [agent] Brief: a hold is like a Redis key with a TTL, but PostgreSQL removes nothing by itself, and the exclusion constraint cannot say `held_until > now()` (tried: "functions in index predicate must be marked IMMUTABLE"). So somebody must write `expired`. Options: A the new booking itself removes the overdue holds in its way (lazy expiration); B only a background worker; C holds in Redis. Recommended A.
- [owner] Asked how A works, then chose it. Why: a convenient mechanism.
- [owner] A hold lasts 15 minutes, not 30. Why: a court must not stand idle for long. [agent] Stripe's payment page lives at least 30 minutes, so we will have to close it ourselves (4-4 or 4-6).
- [agent → owner] No objection: `POST` answers `held` and `held_until`; `GET /bookings` shows live holds; a hold can be cancelled at any time; a repeat with the same key after the end gets the same booking, `expired`. Split: 4-1a database and store, 4-1b the answers of the API.

## 2026-12-25 — Task 4-1a: holds in the database and `internal/store` (issue #61)

- [agent] Migration `000006`: statuses `held` and `expired`, `held_until`; the constraint counts `held` and `confirmed`. `status` has no default any more: a forgotten status must not become a booking nobody paid for. Rolling back turns holds into `cancelled`.
- [agent] `expireHolds` runs in the transaction of `CreateBooking`, after the courts are locked. An overdue hold may have other courts too, so two bookings of different courts can remove the same holds: they are locked by ascending id, like the courts.
- [agent] The time is the clock of the service, given as a parameter, as in `ListUserBookings`: tests need no waiting.
- [agent] Until 4-5 nothing in the API can confirm a booking: every booking expires in 15 minutes. `POST` already answers `held`; `held_until` comes in 4-1b.
- [agent] Tests: the limit to the second, a refusal expires nothing, 20 parallel bookings over the same overdue holds, a property test against a model (random bookings, cancels, payments, a moving clock).
- [agent] Mutation check, 22 mutations, 21 fail a test. Three survived at first, two are closed by new tests. The one left: no `ORDER BY` in `expireHolds` while `FOR UPDATE` stays. For a few holds PostgreSQL sorts them by id anyway, and I did not get another order in a test; it is not promised, so `ORDER BY` stays.
- [agent] Real scenario on the compose service, the end of a hold moved with SQL: Anna holds courts 1 and 2, Boris gets 409; after the end the courts are back in `GET /slots`, Boris books one and Anna's hold becomes `expired` on both; 20 parallel requests over an overdue hold: one 201, 19 × 409. Migration up, down (with held, expired and confirmed rows), up. Test bookings deleted. `make vet test lint` green.
- [agent] Codex review of PR #62, 1 finding, real, fixed: a repeat with the same key after the end of the hold still got `held`, because the database says so until somebody needs the court; the brief promised `expired`. → `BookingByKey` looks at `held_until` too. A test, 3 mutations and `curl`.

## 2026-12-25 — Task 4-1b: `held_until` in the answers (issue #63)

- [owner] Noticed that the brief was skipped: the agent went straight to the code, taking the brief of 4-1 for enough. [agent] Gave it after the code. Options for a booking that is not held: A no field; B the field is `null`; C seconds left instead of a time. Recommended A.
- [owner] Chose A. Why: the answer is shorter and clearer.
- [agent] `POST`, its repeat and `GET /bookings` give `held_until` for a held booking, in the club's zone. Other statuses have no such field, though the database keeps the old value.
- [agent] Whole seconds: the clock of the service has nanoseconds, the database microseconds, and a repeat must get the same answer. Rounded down, so the client's timer never promises more than there is.
- [agent] Tests, mutation check: 8 mutations, each fails a test. Real scenario with `curl` on the compose service: `POST`, a repeat with the courts swapped and `GET /bookings` give the same `held_until`, 15 minutes after the request; a confirmed, a cancelled and an expired booking have none. Test bookings deleted. `make vet test lint` green.
- [agent] Codex review of PR #64: no findings.

## 2026-12-25 — Task 4-2 brief: background worker (issue #65)

- [agent] Started with the brief of graceful shutdown. [owner] Not clear what the worker checks at all. [agent] Explained from the start: a new booking expires only the holds in its way, the rest would stay `held` forever, and later tasks need the moment of expiry (close the Stripe page, tell the waiting list).
- [agent → owner] 4-2 split, the worker first: 4-2a worker, 4-2b graceful shutdown (issue #18).
- [agent] Options for the place: A a goroutine inside the service; B a separate program; C an external cron. Options for the interval: 10 seconds or a minute. Recommended A and 10 seconds.
- [owner] Chose A. Why: simpler. Every 10 seconds, as recommended.

## 2026-12-25 — Task 4-2a: `internal/worker` (issue #65)

- [agent] `worker.Run` does one pass per tick; `store.ExpireOverdueHolds` skips locked holds (`SKIP LOCKED`), so it never waits for a booking and cannot deadlock with it. Its own package: moving it to a separate program by stage 7 means a new `main`, not new logic.
- [agent] The middleware recovers only panics in the goroutines of requests, so a pass has its own `recover`; a pass has 5 seconds.
- [agent] Migration `000007`: an index only on held bookings, by `held_until`.
- [agent] No clean stop yet (4-2b): if the process dies in the middle of a pass, the database rolls it back and the next pass repeats it.
- [agent] Tests: ticks through a channel, no waiting; the worker added to the model test and to the parallel test. Mutation check, 11 mutations, each fails a test.
- [agent] Real scenario on the compose service: an overdue hold became `expired` by itself after 6 seconds, a live hold and a paid booking stayed; the database stopped → an error in the log, `/health` 200, `/ready` 503; started again → the worker went on. Test bookings deleted. `make vet test lint` green.
- [agent] Codex review of PR #66, 1 finding, real, not fixed: if so many overdue holds pile up that one pass needs more than 5 seconds, every pass is rolled back and nothing moves; Codex proposes batches. Measured on the local DB, one run each: 10,000 holds 0.34 s, 100,000 holds 3.1 s. It would take about 150,000 unpaid bookings at once. To be looked at again when a pass also calls Stripe (4-4, 4-6).

## 2026-12-25 — Task 4-2b brief: graceful shutdown (issue #18)

- [agent] Brief: `docker stop` and Kubernetes send SIGTERM, and the service died at once: a booking in flight got "Empty reply from server" (measured; nothing was stored). Go turns the signal into a `context`, one "stop" for the server and the worker; `select` waits for whichever comes first (↔ `asyncio.wait` with `FIRST_COMPLETED`). Options: A wait for the requests in flight at most 8 seconds; B without a limit; C leave as is. Docker kills the process after 10 seconds. Recommended A.
- [owner] Chose A. Why: 8 seconds are enough, slow clients are not taken into account.

## 2026-12-25 — Task 4-2b: graceful shutdown (issue #18)

- [agent] Order of the stop: no new connections, the requests in flight finish, the worker finishes its pass, the pool is closed. Exit code 0; 1 if somebody was cut off, with the reason in the log. A second Ctrl+C kills at once.
- [agent] The worker checks `ctx.Err()` after a tick: when both channels are ready, `select` takes one at random and could begin a pass after the stop.
- [agent] For stage 7: Kubernetes may still send new requests for a moment after SIGTERM, and they are refused. To be solved there.
- [agent] Tests with a real server on a free port: a request in flight gets its answer while new connections are refused; a slow one is cut off and its handler is told; a server that fails by itself. Mutation check, 8 mutations, each fails a test.
- [agent] Real scenario on the compose service: `docker compose stop` in the middle of a booking → 201, the booking is stored, exit 0; a client that sends half of a body → cut off after 8 s, exit 1, before Docker's 10 s. Local binary: one SIGINT and SIGTERM → 0, two → at once, a busy port → 1. Test bookings deleted. `make vet test lint` green.

## 2026-12-25 — Task 4-2b: Codex review of PR #67

- [agent] Codex review, 3 findings:
  1. Real, fixed: a database that hangs held the stop, pgx waits for its connections up to 15 seconds. Reproduced with `docker compose pause db`: killed by Docker after 10 s, exit 137. → closing the pool has 1 second (`closePool`); now 2.5 s and exit 0, with a warning in the log.
  2. Real, fixed: `ctx.Err()` was checked before `select`, and a stop could come in between. → checked after the tick. The mutation check of this line showed that my test caught it only every second time; now a separate test with 50 rounds.
  3. Not fixed: a closed channel of ticks would make `worker.Run` spin. A ticker never closes its channel, and nobody else calls `Run`.

## 2026-12-25 — Task 4-3 brief: price (issue #68)

- [agent] Brief: money is not stored in `float` (0.1 three times is 0.30000000000000004), and the sum is stored in the booking, so that a new price does not change old bookings. Options: A one price per club; B a price per court; C a price that depends on the time of day. Recommended B, and to store money in tetri (4000 = 40 GEL), as Stripe takes it.
- [owner] Chose A, not the agent's B: one price for all courts, for now.
- [owner] Whole lari, not tetri. Why: prices are always round, there will be no fractions anywhere. [agent] Agreed: whole lari are integers too, so nothing is lost by rounding. The price of it: the conversion to Stripe's units, in one place (4-4), and a migration if a price like 37.50 ever appears or a sum is split between four players (a starred task).
- [agent → owner] No objection: the currency belongs to the club; no price, no bookings; split into 4-3a database and calculation, 4-3b the answers of the API.

## 2026-12-25 — Task 4-3a: the sum of a booking (issue #68)

- [agent] Migration `000008`: `price_per_hour` and `currency` in `clubs`, `amount` and `currency` in `bookings`, in both tables only together. Existing clubs get no price: nobody but the club knows it.
- [agent] `CreateBooking` reads the price in its own transaction and stores price × courts × hours. A club without a price answers 409.
- [agent] Mutation check, 12 mutations, each fails a test. Real scenario on the compose service: no price → 409; 40 GEL set, 2 courts for 2 hours → 160 GEL; the price raised to 50 → a repeat gets the same booking with 160, a new one costs 50. Migration up, down, up. Test bookings deleted. `make vet test lint` green.
- [agent] Codex review of PR #69, 1 finding, real, not fixed: two equal requests in parallel, and the club removes its price between them, so the second gets 409 instead of the booking of the first. Nothing is booked twice and the next repeat gets the booking, as with finding 2 of PR #49.

## 2026-12-25 — Task 4-3b brief: price in the API (issue #70)

- [agent] Brief: the sum of a booking goes to `POST`, `GET /bookings` and cancel, one object with the number and the currency. Options for the price of an hour: A only in `GET /clubs`; B also in `GET /slots`. Recommended B.
- [owner] Chose B. Why: to see a fresh price.
- [agent → owner] No objection: a club without a price has `null`; if the price changes while Anna is choosing, the booking takes the new one, she sees it in the answer and has not paid yet.

## 2026-12-25 — Task 4-3b: price in the API (issue #70)

- [agent] `CreateBooking` returns the stored booking instead of the id. The handler no longer calculates the end of the hold a second time, and the first answer and a repeat are made by one function, `toBooking`.
- [agent] `store.Money`: a sum and its currency together, `nil` when the columns are `NULL`.
- [agent] Mutation check, 9 mutations, each fails a test. Real scenario with `curl`: 40 in the list of clubs and in the grid; Anna's booking 160; the price raised to 50 → the grid shows 50 at once, Anna's repeat, her list and her cancel still 160, Boris's new booking 50. Test bookings deleted. `make vet test lint` green.

## 2026-12-28 — Task 4-4 brief: payment through Stripe

- [agent] Brief. When to create the page: A a separate request, B together with the booking. How to call Stripe: A the `stripe-go` library, B our own code on `net/http`. Recommended A in both.
- [owner] Chose A in both. Why: the advantages listed in the brief, and the drawbacks are not that critical.
- [agent] Checked in the docs: GEL is a supported currency; a page lives 30 minutes at least, our hold 15, so we must close it ourselves. Split: 4-4a the link, 4-4b closing the page.
- [owner] Asked whether the Stripe account of the company is enough or colleagues would see it. [agent → owner] A separate account on a personal email: by the docs, admins of an account get into all its sandboxes, private ones too.

## 2026-12-28 — Task 4-4a: a link to the payment page (issue #72)

- [agent] `POST /bookings/{id}/payment` → `{"url": ...}`. Only for a hold that is not overdue, only for its owner. Stripe fails → 502, the booking stays. No key → 503, the rest works.
- [agent] One limit of 5 seconds for the query and Stripe together, less than the 8 seconds of a stop. No transaction is open during the call.
- [agent] The idempotency key is made from the id and `held_until`: a repeat gets the same page. Known limit, by the docs: Stripe also remembers a 500 under the key for a day; such a booking has to be cancelled and made again.
- [agent] Only cards: other methods may confirm the payment days later. Only GEL, EUR, USD: the yen has no minor unit, ×100 would charge a hundred times more.
- [agent] A live key (`sk_live_`) stops the start: this project must not be able to charge a real card.
- [agent] The code is larger than the limit of a task (about 220 lines without tests): the client is not useful without the endpoint.
- [agent] Checks: `make vet test lint`; 14 mutations, each fails a test; the request is accepted by `stripe-mock`, which checks it against Stripe's API description. `curl` on the compose service: no key 503, a wrong key 502 from the real Stripe (the log shows the key masked), somebody else's booking 404, cancelled 409. With a real test key: a repeat gave the same link (0.99 s, then 0.22 s).
- [agent] Codex review of PR #73, three findings. Fixed: Stripe's Adaptive Pricing is switched off, otherwise the customer could be offered another currency with a markup. Not fixed: the club is renamed between two requests for the link → Stripe refuses the repeat, 502 (a window of 15 minutes; to be closed in 4-4b, where the page is stored with the booking). Not fixed: a club with a currency that we do not send to Stripe still takes bookings, which cannot be paid; clubs are set up by us, all are in GEL.
- [owner] Paid on the real Stripe page in test mode and checked the club, the time and the sum. [agent] Stripe's side agrees: paid, 16000 tetri, the id of our booking. The booking stays `held`: we learn about payments in 4-5.
- [agent] The owner's file with the key was named `.evn`, which git does not ignore. Renamed to `.env`; it was never committed.

## 2026-12-28 — Task 4-4b brief: close the payment page

- [agent] The problem: the hold is over, the court is Boris's, Anna's page still takes money for about half an hour. Options: A the worker closes the pages of lost bookings; B a hold of 30 minutes; C do not close, refund later. Where to keep the page: A columns in `bookings`; B a table `payments`. Recommended A in both.
- [owner] Chose A in both. Why: no extra entities in the database; the worker is fine.
- [agent] Split by size: 4-4b stores the page, 4-4c closes it (issue #75).

## 2026-12-28 — Task 4-4b: the page is stored in the booking (issue #74)

- [agent] Migration 000009: `payment_page_id` and `payment_page_url`, both or none. A repeat answers from the database: 3 ms instead of 0.2–0.7 s.
- [agent] The page is made but not stored → 500 without the link: a page we do not know could not be closed. The next request gets the same page from Stripe by the idempotency key.
- [agent] The page is stored whatever the status is: the booking may be cancelled while Stripe is making the page, and the page must be closed all the same.
- [agent] Checks: 9 mutations, each fails a test; the migration up, down, up; real Stripe in test mode: the club renamed → the same link (the finding of Codex in #73 is closed), the page forgotten by our database → the same link again, cancelled → 409. `make vet test lint` green.
- [agent] Codex review of PR #76, two findings, both not fixed. (1) The client disconnects right after Stripe has answered, and the page is not stored: harmless, a link is given out only after it is stored, so nobody has this one. (2) The booking is cancelled at the very moment of the answer, and the client still gets the link: the same as a cancel a moment later, the page is stored and 4-4c closes it.

## 2026-12-28 — Task 4-4c: the worker closes payment pages (issue #75)

- [agent] After expiring the holds, each pass takes up to 10 pages of expired and cancelled bookings, closes them at Stripe and marks them (`payment_page_closed_at`, migration 000010, a partial index). Stripe first, the mark second: a stop in between only means closing once more.
- [agent] Stripe fails → the page is not marked, the next pass tries again, the other pages are not held up. The end of trying: 31 minutes after the hold Stripe closes the page itself.
- [agent] Already paid → an error in the log, "refund it", once. Who refunds and how: 4-6 and 4-7. For 4-5: confirming a booking must also mark its page closed, or a confirmed booking cancelled later would be reported here by mistake.
- [agent] Checks: 14 mutations, one survived (payments switched off), the test is stronger now. Real Stripe: a cancelled and an expired booking → both pages `expired` in 12 seconds, the held one still `open`; a wrong key → an error in the log, the page stays `open`, the right key back → closed; a lost booking with the page the owner paid today → "refund it". `make vet test lint` green.
- [agent] Codex review of PR #77, two findings, both not fixed. (1) Ten or more pages that always fail (the key of another account) take all the places of a pass, and the newer ones wait up to 31 minutes, until the old ones drop out: only after a change of the account. (2) The service is down for more than half an hour, and a payment for a lost booking is never reported: such payments will come through the webhook (4-5), Stripe repeats it; to be checked in 4-6.

## 2026-12-28 — Task 4-5 brief: webhook

- [agent] Stripe tells us about a payment with a signed `POST`; the browser of the customer cannot be trusted with it. Options, when to handle the event: A in the request, B save it, the worker handles it later. Repeats: A by the status of the booking, B a table of events. Recommended A in both.
- [owner] Chose A in both. Why: simpler and faster.

## 2026-12-28 — Task 4-5: webhook (issue #78)

- [agent] `POST /stripe/webhook`: the signature is checked, `checkout.session.completed` makes a `held` booking `confirmed`. The booking is found by its id and the id of the page together: ids start again in a new local database, pages do not.
- [agent] The answers are for Stripe: 200 done, 500 only if the database is down (a repeat will help), 400 not signed. A payment for a lost or unknown booking → 200 and "refund it" in the log: repeats would not help (4-6).
- [agent] A hold that is overdue but not removed yet is confirmed: nobody has its courts.
- [agent] An empty secret is refused explicitly: anybody can sign with it. The API version of the event is not checked: it is set in the Stripe account, and we read only a few basic fields.
- [agent] Until 4-7 a paid booking can be cancelled, but the money is not returned.
- [agent] 14 mutations, each fails a test. `make vet test lint` green.
- [owner] Paid on the real Stripe page in test mode. [agent] The event came through the Stripe CLI, the booking became `confirmed` in the same second. The same event again: 200, nothing changed. The database stopped: 500; started, the event again: 200. The booking marked expired by hand: 200 and "refund it" in the log. No signature or a forged one: 400.
- [agent] Codex review of PR #79, one finding, not fixed: confirmed, then cancelled, then the event comes again → "refund it" in the log. Until 4-7 this is even true, the money is not returned on cancelling. In 4-7 the booking gets a mark of the payment and of the refund, and the repeat must look at it.

## 2026-12-29 — Task 4-6 brief: paid, but the booking is lost

- [agent] The race cannot be forbidden: Stripe and our database have no common transaction. So a second action must correct the first one (a compensation). Options, what to do with a paid expired booking: A always refund; B give the court back if it is free, otherwise refund. Who refunds: A the webhook at once; B the webhook leaves a mark in the database, the worker refunds. Recommended B in both.
- [agent → owner] Accepted B in both. Why: "sounds reasonable".
- [agent] Split: 4-6a give the court back, 4-6b the mark and the refund.

## 2026-12-29 — Task 4-6a: a late payment gives the court back (issue #80)

- [agent] `ConfirmBooking` also takes an `expired` booking: locks its courts in the order of `CreateBooking`, removes the overdue holds in the way, sets `confirmed`. Whether the courts are free is not asked: `booking_courts_no_overlap` refuses if they are not → `ErrLost`.
- [agent] Still lost: cancelled by the customer (they do not want it any more), or the game has started. Until 4-6b: "refund it" in the log.
- [agent] Found on the way: the worker may learn about the payment before the webhook, while closing the page, and it asked for a refund of a booking that the webhook would then confirm. Now it calls the same `ConfirmBooking`. This also helps if the webhook never comes.
- [agent] The model test (`TestHoldsAgainstModel`) now pays through `ConfirmBooking`, also late and twice; a new test runs a late payment sent twice against six new bookings of the same courts.
- [agent] Checks: 13 mutations, each fails a test; `make vet test lint` green. Real Stripe event of yesterday's payment, sent again through the Stripe CLI, the booking put into the database by hand: courts free → `confirmed`; the same event again → nothing changes; Boris holds one of the two courts → `expired`, "refund it"; cancelled → "refund it"; no webhook at all → the worker confirmed it on its next pass.
- [agent] Codex review of PR #81, four findings. Fixed: (1) the worker took a `complete` page for a paid one without looking at `payment_status`; (2) a customer cancels a booking that has just expired, and a late payment then confirms it, see below. Not fixed: (3) "refund it" is in the log, then the courts become free, and the worker confirms the same booking: the decision becomes final with the mark in 4-6b, nobody refunds before that. (4) The start of the game is compared with a time taken up to a few seconds earlier: harmless.
- [owner] About cancelling an expired booking: not a matter of principle, the main thing is that the customer gets the money back; whatever happened first counts. [agent] So cancelling an `expired` booking now makes it `cancelled`, and a late payment does not bring it back. This changes the decision of 4-1 (it stayed `expired`) and its test `TestHoldExpires`.
- [agent] A cancel and a late payment at the same moment: `confirmExpired` checks the status again inside the `UPDATE`. 3 more mutations, each fails a test. Real service: an expired booking with a paid page, cancelled with `curl` → 200 `cancelled`; the worker found the payment → "refund it", still `cancelled`.

## 2026-12-29 — Task 4-6b brief: who returns the money

- [agent] A queue in the database: the webhook or the worker writes down the debt, the worker pays it. Options, where the mark is: A two columns in `bookings`; B a table `refunds`. When the customer sees it: A now; B in 4-7. Recommended A and B.
- [agent → owner] Accepted A and B: no new table, new columns; the API goes to 4-7.

## 2026-12-29 — Task 4-6b: the worker refunds (issue #82)

- [agent] Migration 000011: `refund_needed_at` (we owe the money) and `refunded_at` (Stripe has accepted the refund). `ConfirmBooking` sets the first one itself whenever it answers `ErrLost`; if it cannot, the error is not `ErrLost`, the webhook answers 500 and Stripe sends the event again.
- [agent] The mark is final: a marked booking is never confirmed, also when its courts become free. This closes the finding of Codex in PR #81.
- [agent] The worker makes up to 3 refunds a pass, Stripe first, `refunded_at` second. A repeat is safe: the idempotency key, and Stripe never returns more than was paid (`charge_already_refunded` means done). In random order, so that refunds that always fail do not keep the others out.
- [agent] A payment for an unknown booking still needs a person, "refund it by hand" in the log: there is no booking to write the debt in.
- [agent] Known limits. Stripe remembers a failed answer under the key for about a day, so such a refund may be repeated only after that; it is in the log on every pass. A refund that Stripe accepted and that failed later at the bank is not noticed. Paid, confirmed, cancelled by the customer, and then the event is repeated → refunded; 4-7 makes a refund of every such cancel.
- [agent] Checks: 15 mutations, one survived (a mark on a booking confirmed at the same moment), a test is added; the migration up, down, up; the model test: a paid booking has either the court or the debt, never both. Real Stripe, test mode, two payments of yesterday, the bookings put into the database by hand: Boris holds one of the two courts → 160 GEL returned; `refunded_at` erased, as after a crash → asked again, still one refund at Stripe; a payment refunded by hand → just marked. `make vet test lint` green.
- [agent] Codex review of PR #83, three findings. Fixed: closing pages could take the whole 5 seconds of a pass while Stripe hangs, and refunds would never begin; now it has at most 3. Not fixed: (1) the same event twice at the same moment, one of them confirms the booking, the other still writes "refund needed" to the log: only the log is wrong, the database has no debt. (2) `migrate down` drops the columns together with unpaid debts: we have no production, but such a rollback must never be done there without paying the debts first.

## 2026-12-29 — Task 4-7 brief: cancel and refund

- [agent] Options. How much to return: A everything; B by the time left before the game. Where to show the refund: A only in the answer to the cancel; B in `GET /bookings` too. A booking made less than an hour before its start: A cannot be cancelled, as now; B can, for 10 minutes. Recommended A, B, A.
- [owner] Chose A, A, A. Why: refunds are not needed among the ordinary bookings.
- [owner] Question: why is it `pending` after the cancel? [agent] The cancel only writes down the debt and answers at once; the worker goes to Stripe within 10 seconds.

## 2026-12-29 — Task 4-7: cancelling a paid booking returns the money (issue #84)

- [agent] The status `cancelled` and the debt (`refund_needed_at`) are written by one `UPDATE`: there is no moment when one exists without the other. The rest is done by the worker of 4-6b. A hold, and a booking confirmed before payments existed (no page), are cancelled without a debt.
- [agent] The answer to the cancel has `refund`: `pending` or `done`. A repeat of the cancel shows the current state. `GET /bookings` is not changed: it has no cancelled bookings.
- [agent] A payment and a cancel at the same moment: in either order the booking is cancelled with a debt (a parallel test). The model test cancels paid bookings too.
- [agent] Known: the event of a payment, repeated after an ordinary cancel, writes "paid too late, refund needed" to the log; there is no second refund.
- [agent] Checks: 7 mutations, each fails a test; `make vet test lint` green. Real Stripe, test mode, the payment made by `stripe trigger`, the bookings put into the database by hand: the event → `confirmed`; cancelled with `curl` → `pending`; the worker refunded it in 10 seconds; the cancel again → `done`; the event again → still one refund; a hold cancelled → no `refund`.
- [agent] Codex review of PR #85, one finding, fixed: a broken refund mark made the test panic instead of failing with a message.

## 2026-12-29 — Stage 5 is done in a short form

- [owner] Doubted that a waiting list is needed at all: it is here mostly to learn queues. Decided: three tasks. 5-1 join the list, one court and a time; 5-2 the event "a court is free" through an outbox to SQS (AWS Emulator); 5-3 the worker holds the court for the first in the list. The notification is a line in the log. No leaving the list, no several courts.

## 2026-12-30 — Task 5-1 brief: waiting list

- [agent] Options, what a person waits for: A a certain court; B any one court of the club. If a court is free at this time already: A refuse, "book it"; B put into the list anyway. Recommended B and A.
- [owner] Chose B and A. Why: courts may differ (a leaking roof, an old surface), but that is not so important here; there is no sense in waiting for what is free already. The interface shows the free courts first and only then offers the list.
- [owner] Asked about two hours and several courts, and thinks several courts are not worth a queue. [agent] 1–3 hours in one place, as in a booking: a court must be free for the whole time. Several courts: no, as decided on 29.12.
- [agent] The server checks for a free court too: what the person sees on the screen may be out of date.
- [agent] Split: 5-1a database and store, 5-1b the endpoint.

## 2026-12-30 — Task 5-1a: waiting list, database and store (issue #86)

- [agent] Migration 000012: `waiting_list`, the queue goes by `id`. `UNIQUE` (club, time, user) instead of an idempotency key: nobody needs two places in one queue. A repeat keeps the place.
- [agent] `JoinWaitingList`: first the `INSERT`, then the look at the courts, in one transaction; a court is free → rollback. The other way round, a court freed in between would be missed. For 5-3: lock the club row `FOR UPDATE` before reading the list, then the worker waits for those who are joining right now (the foreign key locks the same row).
- [agent] An overdue hold counts as a free court, as in `ListBusy`: `CreateBooking` will remove it.
- [agent] Known: the user who has a place, while a court is free, gets the refusal but keeps the place. A club without courts puts people into a list that never moves; clubs are set up by us.
- [agent] Checks: 17 mutations, each fails a test, one of them is "check before the insert"; the migration up, down, up; `make vet test lint` green. No endpoint yet, so no `curl`: 5-1b.
- [agent] Codex review of PR #87, one finding, not fixed: the database accepts a place for four hours. The limit (`availability.MaxHours`) is a rule of the product and lives in `BookingTime`, as for bookings; the endpoint in 5-1b must call it, with a test for four hours.
- [owner] Noticed in the quiz: when no court is free for two hours, a person can still play an hour on one court and an hour on another. [agent] This is possible today with two bookings. The list does not refuse in this case: it is for those who want one court for the whole time.

## 2026-12-30 — Task 5-1b brief: the endpoint of the waiting list

- [agent] Options. A number in the queue in the answer: A no; B yes. Until when one can join: A until the start of the game; B not later than an hour before. Recommended A and A.
- [owner] Chose A and B. Why: the queue does not work in an obvious way, a number would only confuse; a hold not paid within the last hour is unlikely. Not sure about ordinary bookings: in real life one can come 5 minutes before and play if a court is free. [agent] Bookings are not changed: they can be made until the start.

## 2026-12-30 — Task 5-1b: `POST /clubs/{id}/waiting-list` (issue #88)

- [agent] The body is `start` and `hours`, the answer is 201 with `id`, the club and the time; a repeat gets the same. A court is free → 409, "book it". No `Idempotency-Key`: the `UNIQUE` of the table does its work.
- [agent] The time is checked by `availability.WaitingTime`: the rules of a booking plus `CancelBefore`, the same hour after which a paid booking cannot be cancelled. If that rule changes, this one follows. Four hours are refused (the finding of Codex in PR #87).
- [agent] A club without a price → 409: it cannot be booked, there is nothing to wait for.
- [agent] Known: a repeat sent in the last hour gets 400, the place stays in the list.
- [agent] Checks: 16 mutations, each fails a test; `make vet test lint` green. `curl` on the compose service: all courts free → 409; Boris takes all three → Anna 201, again → the same id, Boris 201; one hour of the two → 201; 4 hours, less than an hour before → 400; unknown user 401, unknown club 404; Boris cancels → Anna gets 409, the places stay: nobody serves the list until 5-3.
- [agent] Codex review of PR #89, two findings. Fixed: the club is deleted between the look-up and the insert → 404, not 500. Not fixed: a club without courts gives a place in a list that never moves; known since 5-1a, clubs are set up by us.

## 2026-12-30 — Task 5-2 brief: a message that a court is free

- [agent] The booking is in PostgreSQL, the message goes to SQS, and they have no common transaction: a crash in between loses one of the two. So the message is first a row in the table `outbox`, written in the transaction that frees the court, and is sent later. The price: it may be sent twice, so 5-3 must not be hurt by a repeat. With one database the table alone would be enough; SQS is here to learn it, and because the worker becomes a separate program at stage 7.
- [agent] Options. Who writes the row: A our SQL in the three places that free a court; B a trigger. Who sends: A the worker every 10 seconds; B a separate goroutine every second. Recommended A and A.
- [owner] First leaned to the trigger: much of our logic is in SQL already. In Python they had it all in the code, so this is unfamiliar; asked what the worker does and what Stripe has to do with it. [agent] A query is called from Go and can be read there, a trigger cannot. Sending goes before the steps with Stripe, so a stuck Stripe does not hold it up.
- [owner] Chose A and A. A decision like the `CASE` in the cancel query they would make in the code and then write the result.
- [agent] Agreed, for new code and for queries that are changed anyway: `SELECT ... FOR UPDATE`, an `if` in Go, then the `UPDATE`.
- [agent] Split: 5-2a the table and the writing, 5-2b SQS and the sending.

## 2026-12-30 — Task 5-2a: outbox (issue #90)

- [agent] Migration 000013: `outbox`, one row per freed court and time, `sent_at` is empty until it is sent. No foreign keys: they would lock the row of the club on every cancel, and 5-3 is going to lock it too, a way to a deadlock.
- [agent] `addFreedCourts` is called by the cancel, by the worker that expires holds, and by `expireHolds` (a new booking or a late payment removes an overdue hold). A message means "look here", not "it is free": a new booking may have taken the court already.
- [agent → owner] `CancelBooking` now decides in Go. The row is locked first: otherwise a payment that comes at this moment would be missed, and the money not returned.
- [agent] Checks: the old and the new cancel on 288 combinations (status, page, refund, time, user) give the same results; 16 mutations, each fails a test; the migration up, down, up; `make vet test lint` green. The compose service: two courts cancelled with `curl` → two rows, the cancel again → no more; an overdue hold → the worker wrote one.

## 2026-12-30 — Task 5-2b brief: from the outbox to SQS

- [agent] Options. Who creates the queue: A a separate step of compose, as Terraform will do in the real AWS; B the service at start. Sent rows: A keep, with `sent_at`; B delete. Recommended A and A.
- [agent → owner] Accepted A and A: looks reasonable.
- [agent] Found in the emulator: queues are in memory; its certificate is only for `localhost`; it sends usage statistics to AWS unless it is told not to. Switched off, the owner was told and did not object. In the runs of 14.12 it was on.

## 2026-12-30 — Task 5-2b: the worker sends freed courts to SQS (issue #92)

- [agent] Each pass takes up to 10 rows, the oldest first: SQS, then `sent_at`. The first failure ends the sending until the next pass. A crash in between sends the message twice; its `id` is the id of the row, so a repeat can be recognised.
- [agent] Before the steps with Stripe, at most 1 second of the 5: a queue that hangs does not stop refunds.
- [agent] `aws-sdk-go-v2`, package `internal/queue`. The address and the keys come from the `AWS_*` variables: the same code for the emulator and the real AWS. `SQS_QUEUE_URL` is optional, without it the rows wait (`make run`).
- [agent] compose: `aws-emulator`, `queue` (creates the queue and exits), and `api` in the network of the emulator, because of the certificate. The price: when the emulator is restarted, `api` is cut off until the next `make up`. Local only.
- [agent] The image grew from 9 to 17.5 MB: the AWS library.
- [agent] Checks: 14 mutations, one survived (no own time limit for the queue), the test is stronger now; `make vet test lint` green. The compose service: two courts cancelled → both messages in the queue in 4 seconds; the emulator frozen → an error in the log, `/ready` 200, the row waits; unfrozen → it arrives; the emulator restarted → `make up` brings the queue and the service back.
- [agent] Codex review of PR #93, five findings. Fixed: (1) the queue had taken its second from the refunds: closing pages now has at most 2 seconds, not 3, so refunds keep their 2; (2) a message taken by SQS at the last moment was not marked and would be sent on every pass: the mark has the time of the whole pass now; (3) the image of the emulator was built only for Apple Silicon. Not confirmed: after a restart of the emulator `make up` does not restart `api`; checked again with a real message, it does. Not fixed: `SQS_QUEUE_URL=https://` passes the check; it is seen in the log on the first message.

## 2026-12-30 — Task 5-3 brief: the court goes to the first in the list

- [agent] SQS hides a message that was read for 30 seconds; whoever has done the work deletes it. A crash before that → the message comes again. Harmless: the hold and the removal from the list are one transaction. The list is read from the beginning, the first one for whom a court is free for the whole time gets it.
- [agent] Options, not paid in 15 minutes: A the place is lost; B it stays. Who reads the queue: A our worker; B a separate goroutine. Recommended A and B.
- [owner] Chose A. Why: it is a queue, if you walk away, you go to the end; did not see it, your problem.
- [owner] Instead of the second choice proposed to look at the whole worker: what it does, what is urgent and what is not, and split it, for example in two.
- [agent] Two groups: courts (expire holds, send, read the queue: seconds matter) and Stripe (close pages, refunds: they must not be forgotten, but can wait). Options: A two workers; B three, with a separate reader. Courts every: A 10 seconds; B 2 seconds. Recommended A, which changes the earlier advice: one pass can send and read at once, a separate reader is not faster. And B.
- [owner] Agreed with both.
- [agent] Split: 5-3a two workers, 5-3b choosing the first and holding, 5-3c reading the queue.

## 2026-12-30 — Task 5-3a: two workers (issue #94)

- [owner] The idea of the split. [agent] The code.
- [agent] `worker.Run` runs any pass; `Courts` (every 2 seconds) and `Stripe` (every 10) are two passes, each in its own goroutine with its own 5 seconds. Stripe is not started without a key. A stop waits for both.
- [agent] Closing pages has its 3 seconds back: it no longer shares them with the queue.
- [agent] Checks: `sendFreed`, `closePages`, `refund` are word for word the old ones; 9 mutations, each fails a test; `make vet test lint` green. The compose service with `api.stripe.com` pointed at an address that never answers: the Stripe worker is stuck and logs errors, freed courts are sent in about 2 seconds all the same.
- [agent] Codex review of PR #95, two findings, both fixed. (1) Closing pages stays at 2 seconds, not 3: the refunds get at least 3. (2) No test checked that a stuck worker does not hold up the other one: `startWorkers` and its test are added.

## 2026-12-30 — Task 5-3b brief: choosing the first

- [agent] The list is walked from the beginning; who does not fit is passed over and stays; one freed court may serve several people. The hold and the removal from the list are one transaction.
- [agent] Options, a person in the list has already booked a court for this time: A hold a court all the same; B remove them from the list without a hold. Recommended B.
- [agent → owner] Accepted B: the reasoning is logical.

## 2026-12-30 — Task 5-3b: hold a freed court for the first in the list (issue #96)

- [agent] `GiveFreedCourts` reads the list and the taken courts, decides in Go, and writes the hold with the same code as `CreateBooking` (`insertHold`, taken out of it). The court with the smallest id is given. Those whose game has started get nothing.
- [agent] Removed without a hold only if one booking covers the whole time they wait for: with 19-20 booked and 19-21 waited for, they stay.
- [agent] The order of the locks: courts by id, then the club, as in a booking. In 5-1a only "lock the club" was written down; taken before the courts it would deadlock with bookings.
- [agent] Checks: 17 mutations, each fails a test, one of them is the club before the courts; a property test (random bookings and lists: nobody who could play is missed, who came first is served first); everything in parallel: join, book, cancel, give; `make vet test lint` green. A booking with `curl` works as before, also repeated. Nothing calls the function yet: 5-3c.
- [agent] Known: places whose time has passed stay in the table, nobody reads them.
- [agent] Codex review of PR #97, one finding, fixed. Two hours became free in two messages; Anna, the first, waits for the second hour, Boris for both. By the message about the first hour only Boris was considered, and he took both. Now every message makes us walk the whole list of the club. The time in the message is not needed for the choice any more.
- [agent] After this change: 16 mutations, each fails a test; Codex's case is in `TestGiveFreedCourts`; `make vet test lint` green again.

## 2026-12-30 — Task 5-3c brief: reading the queue

- [agent] First the court, then the message is deleted; a failed one is not deleted and comes again in 30 seconds. Options, a message that can never be processed: A nothing, SQS drops it after 4 days; B a dead-letter queue, where SQS moves it after 5 attempts. Recommended B; the emulator can do it, checked.
- [owner] Chose A. Why: no sense in one more queue now.

## 2026-12-30 — Task 5-3c: the first in the list gets the court (issue #98)

- [agent] The third step of the courts worker: up to 10 messages, `GiveFreedCourts` for the club of each, a line in the log for everybody who got a court, then the message is deleted. An empty queue makes the pass wait for a second (long polling).
- [agent] Without `SQS_QUEUE_URL` the waiting list is not served.
- [agent] Checks: 15 mutations, each fails a test; `make vet test lint` green. The whole story on the compose service: Boris has all three courts, Anna and he join the list, he cancels and two courts are taken by a third person → Anna has a hold in about a second, Boris still waits; her hold is made overdue → Boris gets the court in a few seconds; the queue is empty. A message that is not JSON → an error in the log, the service goes on.
- [agent] Codex review of PR #99, three findings. Fixed: a message without `club_id` was taken for a done one and deleted. Not fixed: (1) with `LOG_LEVEL=warn` the notification is not visible: it is a stub, the hold is in `GET /bookings`, a real one will not go through the log. (2) SQS hangs on deleting a message → the rest of the messages of this pass wait 30 seconds: nothing is lost, and with a hanging SQS there would be no new messages either.

## 2026-12-30 — Stage 6 plan and task 6-1 brief: metrics of requests

- [agent] Plan: 6-1 metrics of requests, 6-2 Prometheus and Grafana in compose, 6-3 metrics of bookings, queue and workers, 6-4 trace API → database, 6-5 the trace goes on through outbox and SQS to the worker.
- [agent] A log line tells about one request, a metric about all of them: how many errors in 5 minutes, how fast 95% are answered. The service keeps the numbers in memory, Prometheus comes for them. Labels must have few values: every combination is a series in memory.
- [agent] Options. The library: A `prometheus/client_golang`; B OpenTelemetry for metrics too. Where `/metrics` is: A on 8080; B on its own port. Recommended A and B.
- [owner] First Prometheus, on a separate port. Gave no reasons.

## 2026-12-30 — Task 6-1: metrics of requests (issue #100)

- [agent] One metric, the histogram `http_request_duration_seconds` with `route` and `status`. It counts the requests too, so there is no separate counter, unlike in the brief.
- [agent] `route` is the pattern of the router with the method in it (`POST /bookings/{id}/cancel`). No label for the method: a client can invent any. Requests without a route (404, 405) are `none`.
- [agent] The port is `METRICS_PORT`, 9091 by default: 9090 is the port of Prometheus itself. If it is taken, the service does not start; if the server of metrics fails later, the service goes on. Metrics of Go and of the process come with the library.
- [agent] Checks: 18 mutations, each fails a test; `make vet test lint` green. The compose service: cancels of bookings 1 and 2 → one series with 2; an unknown path and an invented method → `none`; `/metrics` on 8080 → 404; a stop → exit code 0. The image is 19.7 MB.
- [agent] Known: a request that breaks after its status was sent is counted with that status, the same as in the log.
- [agent] Codex review of PR #101, one finding, not fixed: the port of metrics listens on all interfaces, so `make run` shows it to the local network, as 8080 already does. On `127.0.0.1` inside a container Prometheus could not reach it. In compose it is bound to this machine only; in Kubernetes and AWS the network must keep it closed.

## 2026-12-30 — Task 6-2 brief: Prometheus and Grafana

- [agent] Prometheus comes for `/metrics` every few seconds and keeps the history, Grafana asks Prometheus and draws. A counter only grows, so the graphs show `rate`, how fast it grows.
- [agent] Options. The dashboard: A a file in the repo; B made by hand in the browser. Start: A always with `make up`; B a separate command. Recommended A and A.
- [owner] Chose A and A. Why: they will be needed later anyway, and a file is a good solution for tests.

## 2026-12-30 — Task 6-2: Prometheus and Grafana in compose (issue #102)

- [agent] `deploy/prometheus/prometheus.yml`: every 5 seconds from `aws-emulator:9091` (`api` lives in its network). `deploy/grafana`: where the data is and the dashboard `http.json`, four panels: service up or down, requests per second, share of 5xx, 95% answer time.
- [agent] Grafana has no volume, everything comes from the files. To look, no login; to edit, `admin`/`admin`, and the change must be exported into the file.
- [agent] Found by a check: a single error 500 was not on the graph. Its series appears with 1 at once, and `rate` sees no growth. The option `created-timestamp-zero-ingestion` of Prometheus (experimental) puts a 0 before it. A managed Prometheus may not have it: remember at stage 8.
- [agent] Checks on compose: every query of the dashboard asked through Grafana gives numbers; the database stopped → the share of errors grows, one 500 among some 45 requests → 2.5%; `api` stopped → 0, DOWN. Both take about 290 MB of memory. Not checked: how it looks in a browser.
- [agent] Known: the first bucket is 5 ms and our answers are faster, so the 95% line stays at about 4.75 ms, "somewhere below 5 ms".
- [agent] Codex review of PR #103, one finding, fixed: every graph looked one minute back, so on a week, where the points are more than a minute apart, a short burst of errors could fall between them. The window is `$__rate_interval` now: Grafana makes it longer together with the step, 20 seconds at the least.

## 2026-12-30 — Task 6-3 brief: metrics of bookings, the queue and the workers

- [agent] HTTP shows neither why a booking was refused (409 is both "taken" and "the club has no price") nor that a worker has stopped: nobody calls it. New kind of metric: a gauge, the value now, up and down.
- [agent] Options. A broken worker: A count its errors; B keep the time of the last successful pass, which also catches a worker that is stuck and silent. The number of unsent rows in `outbox`: A the worker counts them in every pass; B a query each time Prometheus comes, so `/metrics` hangs together with the database. Recommended B and A.
- [agent → owner] Accepted B and A: the reasoning sounds fine.
- [agent] Split: 6-3a attempts to book, 6-3b outbox, queue, workers.

## 2026-12-30 — Task 6-3a: attempts to book by result (issue #104)

- [agent] The counter `booking_attempts_total` with `result`: `created`, `taken`, `no_price`, `repeat`, `refused`, `error`. All six are there from the start with 0, so the first one is seen by `rate` without the option of Prometheus from 6-2.
- [agent] `CountBookings` wraps the database: the same methods, only `CreateBooking` also counts. Neither the handler nor the store knows about metrics.
- [agent] Not counted: a repeat with a known key, a wrong time (400, the database is not asked), holds given to the waiting list.
- [agent] Checks: 11 mutations, each fails a test; `make vet test lint` green. The compose service: Anna books → `created` 1, her repeat changes nothing, Boris on the same court → 409 and `taken` 1, an unknown user → `refused` 1; the new dashboard "Padel: bookings" gives these numbers through Grafana.

## 2026-12-30 — Task 6-3b: see when a worker has stopped (issue #106)

- [agent] Split again: 6-3b the workers, 6-3c unsent rows of `outbox` and the length of the queue.
- [agent] `worker_last_success_timestamp_seconds` for `courts` and `stripe`: when the last pass without a single error began. A pass now says whether all went well (`bool`, not an `error` as in the brief: the errors are in the log already, with their details). `worker.Watch` wraps the pass, as `CountBookings` wraps the database.
- [agent] The service keeps the time, not the age: the age is counted by the graph, `time() - ...`, so it grows even if the worker is stuck.
- [agent] One refund that Stripe always refuses keeps the Stripe worker "broken": right, somebody waits for the money.
- [agent] Checks: 21 mutations, two survived (the lists of pages and of refunds failed together in the test), the test is stronger now; `make vet test lint` green. The compose service: the database stopped → both lines grow; SQS frozen → only the courts grow, Stripe goes on; both are back → normal again by itself.
- [agent] Codex review of PR #107: nothing found. The first runs hung: the model `gpt-6.2-sol` was at capacity, and Codex waits 5 minutes before each new try. [owner] Asked to stop all the processes of Codex and try again. That did not help; another model, `gpt-6.1-sol`, did.

## 2026-12-30 — Task 6-3c: messages that wait (issue #108)

- [agent] Two gauges: `outbox_unsent_messages` and `queue_messages`. `worker.CountBacklog` wraps the pass of the courts and counts after it, also after a failed one: that is when messages pile up. Without a queue there is no `queue_messages` at all, not a zero.
- [agent] `queue_messages` is the sum of two numbers of SQS, the messages that can be read and the hidden ones: a message that cannot be handled is hidden for 30 seconds after every try, and the first number alone would nearly always be 0.
- [agent] If the counting fails, the old number stays and the pass is a failed one, so the graph of the workers shows it.
- [agent] The price: one more request to SQS every 2 seconds, about 1.3 million a month. At stage 8 the service also needs the right `sqs:GetQueueAttributes`.
- [agent] Checks: 17 mutations, each fails a test; `make vet test lint` green. The compose service: SQS frozen, a booking cancelled → `outbox` 1; SQS is back → 0; a message that is not JSON → the queue stays at 1.
- [agent] Codex review of PR #109: nothing found.

## 2026-12-30 — Task 6-4 brief: the trace of a request

- [agent] A metric says that bookings are slow, a trace says why: one request step by step, with the time of each query. The number of the trace travels in `ctx`, which we pass to the database anyway.
- [agent] Options. Where to look: A Jaeger, its own page; B Tempo, inside Grafana. The queries: A the library `otelpgx`, every query is a step; B a step by hand in every method of the store. Recommended A and A.
- [owner] Chose Tempo and `otelpgx`. Why: no need for one more service and one more page. [agent] Tempo is a container too, but it has no page of its own.

## 2026-12-30 — Task 6-4: the trace of a request (issue #110)

- [agent] `httpapi.TraceRequests` (the library `otelhttp`) makes a trace of every request but `/health` and `/ready`; `otelpgx` adds the queries: the text with $1, never the values. The line `request` in the log has `trace_id`.
- [agent] The address is `OTEL_EXPORTER_OTLP_ENDPOINT`, the usual name in OpenTelemetry; without it there are no traces. They are sent in the background, a request does not wait. At a stop the last ones get half a second.
- [agent] A trace number that comes from the client is ignored: anybody could send any. The workers are not traced: `otelpgx` records nothing without a trace in `ctx` (6-5).
- [agent] The dashboard "Padel: traces": the last requests and one trace below, no login needed.
- [agent] Checks: 15 mutations, each fails a test; `make vet test lint` green. The compose service: somebody holds the row of the court, a booking takes 996 ms → the trace shows 980 of them on `SELECT id FROM courts ... FOR NO KEY UPDATE`; no values in it; Tempo stopped → requests are answered as before, a warning in the log, a stop with code 0. The page was looked at in a browser. No test in Go covers that the pool is connected to `otelpgx`, only this check does.
- [agent] The image is 38.1MB, it was 19.7 MB. Tempo takes about 30 MB of memory.
- [agent] Codex review of PR #111: nothing found.

## 2026-12-30 — Task 6-5 brief: the trace through outbox and SQS

- [agent] The number of the trace is in `ctx`, and `ctx` is gone when the request is over. So the number is kept next to the data, in the row of `outbox` and in the message, and the worker puts it back into its `ctx`.
- [agent] Options. A the worker goes on with the same trace: the whole story in one picture, but if the queue stood for an hour, the trace is an hour long; B a trace of its own with a link to the first. Recommended A.
- [owner] Chose A: it is logical to go on with the same trace.

## 2026-12-30 — Task 6-5: the trace through outbox and SQS (issue #112)

- [agent] Migration 000014: `outbox.traceparent`, the standard short string of OpenTelemetry; the message in SQS has the same field. The package `tracectx` turns `ctx` into the string and back.
- [agent] Two new steps: "send freed court" and "give freed court", the second one hangs on the first. A hold that the worker has expired has no request, its trace begins with the sending.
- [agent] A failed sending is not recorded: it is tried every 2 seconds, an hour without SQS would add up to 1800 steps. The log has it. A failed giving is recorded as an error.
- [agent] The first query of a kind on a connection has a second line of the same name inside: PostgreSQL prepares it, later ones do not.
- [agent] Tempo leaves the last 30 seconds out of the list of requests; locally it is 1 second now, so a new request is in the list in about 15 seconds.
- [agent] Checks: 15 mutations, each fails a test, one more does not compile; the migration up, down, up; `make vet test lint` green. The compose service: Anna waits, Boris cancels → one trace: his request 5 ms, 1.6 seconds of waiting for the worker, the message sent, a hold for Anna. She does not pay → a trace that begins with the sending. The page was looked at in a browser.
- [agent] The migration goes first, then the new service: the old one does not mind the column, the new one needs it.
- [agent] Codex review of PR #113: nothing found.
