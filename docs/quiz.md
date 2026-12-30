# Quiz

## 2026-12-14 — Go toolchain

1. Copy `hello` to another Apple Silicon Mac without Go — runs? On Linux?
   - [owner] Runs on the system it was built for without Go; for Linux it must be rebuilt for Linux.
   - [agent] Correct. Mach-O vs ELF; cross-compile from Mac: `GOOS=linux GOARCH=amd64 go build`.
2. `go.mod` says `go 1.27.5`, colleague has Go 1.25, `GOTOOLCHAIN=auto`, runs `go build`. What happens?
   - [owner] Not sure; maybe it refuses like a version check, or fails on missing modules.
   - [agent] Partly wrong. Since 1.21 the `go` line is a strict minimum; with `auto` Go downloads toolchain 1.27.5 and builds with it (like uv, not pip). With `GOTOOLCHAIN=local` — error. Go 1 compatibility promise: old code builds on new Go.
3. Why is hello 2.3 MB vs a few bytes of Python?
   - [owner] The binary carries what it needs to run; Python needs an installed interpreter.
   - [agent] Correct in essence; term: not an interpreter but the Go runtime (GC, goroutine scheduler, allocator) plus statically linked packages.

## 2026-12-14 — golangci-lint and errors

1. `_ = os.Remove("nope.txt")` — does errcheck complain?
   - [owner] No — the result is explicitly not checked.
   - [agent] Correct. `_ =` is a visible, deliberate discard; errcheck accepts it by default (`check-blank: false`).
2. Unused `x := 5` in `main` — fails at `go build` or at `golangci-lint run`?
   - [owner] Unsure; probably the build fails, otherwise the linter would be needed for it.
   - [agent] Correct: compile error `declared and not used: x`. Unused imports too. Unused *functions* are not a compile error — that is the linter's job (`unused`).
3. Why run the linter in CI if the agent can run it locally before commit?
   - [owner] To double-check in case something was missed; environment may differ.
   - [agent] Correct; plus: CI is a gate that cannot be forgotten or skipped, runs one pinned version on a clean machine, and blocks merge — the check does not depend on trusting the agent's "I ran it".

## 2026-12-14 — kind

Guesses before run:
- (a) `docker ps` after create — [owner] one container, "padel". Result: correct, one node container `padel-control-plane`.
- (b) kubectl 1.33 vs cluster — [owner] don't know. Result: skew warning, client 1.33 vs server 1.37, supported ±1.

1. `docker ps` shows one container, but the cluster runs ~10 system pods. Where are they?
   - [owner] Maybe there are no pods yet; Docker doesn't see them because they are inside Kubernetes.
   - [agent] Second half correct. System pods exist from the start (apiserver, etcd, scheduler, controller-manager, coredns, kube-proxy, CNI). The node container runs its own containerd; pods are containers of that inner runtime, invisible to the host Docker. Mac → OrbStack VM → Docker container (node) → containerd → pod containers.
2. Why was the node `NotReady` after 4 s?
   - [owner] Liveness/readiness probes, nothing is up yet; don't know what CNI is.
   - [agent] Wrong mechanism: probes are for pods, not nodes. Node is NotReady until the network plugin (CNI — Container Network Interface: gives pods IPs and connects them) is running; becomes Ready in ~10–30 s.
3. `docker rm -f padel-control-plane` — will Kubernetes restore it?
   - [owner] No — removing the container removes the whole Kubernetes.
   - [agent] Correct. Kubernetes restores pods because controllers in the control plane watch them; the node container is managed by Docker/kind, and the control plane itself lived in it — nobody is left to restore. Recreate with `kind create cluster`; desired state lives in manifests in git.

## 2026-12-14 — Terraform

Guesses before run:
- (a) Files after `apply` besides main.tf / hello.txt — [owner] don't know. Result: `.terraform/` (provider binaries), `.terraform.lock.hcl` (provider versions), `terraform.tfstate`; after destroy also `terraform.tfstate.backup`, state shrinks to empty.
- (b) Second `plan` right after `apply` — [owner] will show the new file and propose deleting it unless approved. Result: wrong — "No changes. Your infrastructure matches the configuration." Plan compares config with reality; it deletes only what was removed from config, or on `destroy`.

1. After `apply`, delete hello.txt by hand (`rm`), then `terraform plan`. What does it say?
   - [owner] It will report a difference.
   - [agent] Correct. Refresh sees the file is gone (drift) → plan `+ create`, 1 to add: Terraform restores the desired state.
2. After `apply`, delete `terraform.tfstate`, then `terraform destroy`. What happens to hello.txt? What would that mean in AWS?
   - [owner] We lose the list of resources; maybe Terraform creates an empty state or tries to rebuild it from other files.
   - [agent] First half correct. It does not rebuild state by scanning: destroy finds nothing to destroy, hello.txt stays. In AWS: RDS keeps running and billing, Terraform no longer knows it; next apply tries to create a second one (or fails on a name conflict). Recovery: `import` by hand. Hence remote state (S3, versioned, with locking).
3. Which go into git: `.terraform/`, `.terraform.lock.hcl`, `terraform.tfstate`? Why?
   - [owner] Lock file yes, the rest no.
   - [agent] Correct. `.terraform/` = downloaded binaries, recreated by `init` (like .venv). `tfstate` holds all attributes in plain text, including secrets (e.g. RDS password) — never in a public repo; also local copies diverge between people/machines.

## 2026-12-14 — AWS Emulator

Guess before run:
- Bucket survives container restart? — [owner] No, there is no volume to keep it. Result: correct — `aws s3 ls` after restart is empty (exit 0), queue gone too. [agent] Nuance: a volume is mounted, but it holds only per-run credentials, config and CA cert; the emulator keeps resources in memory by design. Restart = clean state.

1. Run `aws s3 ls` in the main shell (without env.fish) — what happens now, and after 0b with a real profile?
   - [owner] Now: emulator user data; after 0b: my real account.
   - [agent] First half wrong: env vars live only in the subshell. Main shell reads `~/.aws/config`/`credentials`, which don't exist → "Unable to locate credentials". After 0b — correct, the real account.
2. Why did requests still authenticate after restart, though the emulator generates new keys each run?
   - [owner] Skipped.
   - [agent] The CLI reads the credentials file on every call; on start the emulator rewrites it in the mounted dir, so the CLI picks up new keys. Without the mount the keys would stay inside the container.
3. In the emulator shell, `set -e AWS_CA_BUNDLE`, then `aws s3 ls` — what happens and why?
   - [owner] Don't know what a CA bundle is.
   - [agent] TLS fails (certificate verify failed): the emulator's HTTPS cert is signed by its own CA, unknown to the system trust store. `AWS_CA_BUNDLE` = Python `requests`' `verify=` / `REQUESTS_CA_BUNDLE`.

## 2026-12-14 — AWS account: MFA on Builder ID

1. Phishing copy of the AWS sign-in page, you typed email and password. Can the attacker sign in with passkey? With TOTP?
   - [owner] No — a passkey is required and the attacker doesn't have it. (TOTP part not answered.)
   - [agent] Passkey part correct, but the mechanism matters: the passkey is bound to the domain, so the browser will not sign for a fake domain at all. With TOTP the attacker can relay: the fake page asks for the 6 digits, you type them, the attacker submits them to real AWS within 30 s → signed in. TOTP protects against a leaked password, not against phishing.
2. Why is a second MFA device more important in this account than in an old-style account with root?
   - [owner] If this one breaks, no passkey is left. Has a backup email — unsure if it helps.
   - [agent] Correct. Old-style root had a recovery flow (email + phone verification); the new experience docs say losing all MFA devices = account unrecoverable. Whether a backup email helps is not stated — do not rely on it.
3. Why not press "Activate advanced features"?
   - [owner] It turns the Free plan into Paid; advanced features are not needed; IAM is not needed because we work through the CLI.
   - [agent] Partly. Activation requires upgrading to Paid first (credits start burning); not mentioned: it is irreversible and removes spend limits. Misconception: the CLI does not bypass IAM — every API call, from console or CLI, is authorized by IAM; `aws login` gives temporary credentials of an IAM role. We don't need IAM *users*, not IAM itself.

## 2026-12-14 — AWS CLI profile via `aws login`

1. `aws logout --profile padel`, then `get-caller-identity --profile padel` — what happens?
   - [owner] Nothing shown, we are logged out; unsure whether data remains.
   - [agent] Correct. Logout deletes the cached tokens; the `[profile padel]` section only points at the session, it holds no keys → credentials error with a hint to run `aws login`.
2. Which is dangerous in a public repo: `~/.aws/config` or a file from `~/.aws/login/cache/`?
   - [owner] Looked at both: cache has tokens, config has only the session ARN, profile name and region.
   - [agent] Correct, and checked by hand. Cache = temporary keys + refresh token (anyone holding it is you until it expires). Config = no secrets, but exposes account ID and role name.
3. Why is a full-admin role via `aws login` safer than an admin IAM user with access keys?
   - [owner] Could not name a reason; IAM user is configurable, here we got some full role.
   - [agent] Question was unfair — keys vs roles had not been explained. Reasons: temporary keys expire (access keys live until revoked); getting them requires password + MFA every login (access keys bypass MFA); nothing long-lived to rotate or leak. Owner's point is valid as a trade-off: an IAM user can be given narrower rights; here the role is full admin by design of the new experience.

## 2026-12-14 — Repository setup

1. New pet project in another folder, `git commit` without setup — which email?
   - [owner] The global one — Polydom's. Would rather make the personal one global (not writing to Polydom now).
   - [agent] Correct: per-repo `user.email` lives in that repo's `.git/config`; elsewhere the global one applies.
2. Why `*.tfstate` is ignored but `.terraform.lock.hcl` is committed?
   - [owner] Thought the lock file should be ignored too, like a venv; or it just gets regenerated on clone.
   - [agent] Wrong — mixed up two files. `.terraform/` = downloaded provider binaries ≈ `.venv` → ignored. `.terraform.lock.hcl` = exact provider versions + checksums ≈ `uv.lock` / `poetry.lock` → committed, so the owner, the agent and CI get the same provider. Without it `init` picks the newest version allowed by constraints — silent drift. `tfstate` = state with secrets → ignored. (Owner had this right in the 0a quiz.)
3. Why did the first commit go straight to `main`?
   - [owner] To initialize; another branch can't be created there — a GitHub rule.
   - [agent] Partly. Not a GitHub rule: a branch is a pointer to a commit, and a PR merges one branch into another existing one. With zero commits there is no `main` to target, so a PR has nothing to merge into.

## 2026-12-14 — 0c-2: Go module, layout, /health

1. Another project imports `github.com/Kairick/go-padel-booking/internal/httpapi` — what happens and when?
   - [owner] It will try to pull it from GitHub and import it.
   - [agent] Half right. `go get` does download the module (the repo is public), but the build fails at compile time: `use of internal package ... not allowed`. Only code inside the tree rooted at the parent of `internal/` (here: the whole module) may import it. Enforced by the compiler, unlike Python's `_` convention.
2. Router gets `mux.HandleFunc("POST /health", ...)`. What do `POST /health` and `DELETE /health` return?
   - [owner] POST runs its handler; DELETE returns 405 and a line is written to the log.
   - [agent] POST and 405 correct. No log line: `ServeMux` answers 405 itself and logs nothing; our code logs nothing either. What does change: `Allow: GET, HEAD, POST`.
3. `health` sleeps 5 s; two clients call `/health` at once. When does the second get its answer?
   - [owner] After 5 seconds, requests run concurrently.
   - [agent] Correct: `net/http` serves each request in its own goroutine, both answer after ~5 s.

PR comments [owner] (answered in the PR): import path of our own `internal` package (`cmd/api/main.go:9`); slice of anonymous struct literal in the test table (`router_test.go:11–18`). [agent] First reply misread line 18, corrected.

## 2026-12-14 — 0c-3: CI in GitHub Actions

1. In job `test` the `go build` step fails. What happens to the `go test` step and to job `lint`?
   - [owner] The job fails and nothing further runs.
   - [agent] Half right. Inside `test` — yes, later steps are skipped. But `lint` is a separate job on its own VM: it runs to the end anyway (seen in the planted-bug run: `lint` red, `test` green — independent).
2. Why pin the linter version and take Go from `go.mod` instead of "latest"?
   - [owner] Latest may bring new rules we didn't expect, and CI breaks.
   - [agent] Correct. Plus the general point: CI must check with the same tools as locally, otherwise "green on my machine, red in CI" (or the reverse). Same for Go: a new version may add `vet` checks or change behaviour. Upgrades become a deliberate commit, not a surprise.
3. Which line makes `deploy` wait, and what if `test` is green and `lint` red?
   - [owner] `needs`; it won't start if both fail.
   - [agent] `needs: [test, lint]` — right. Correction: it needs *all* listed jobs green, so one red (`lint`) is enough — `deploy` is skipped.

## 2026-12-14 — 0c-4: config and structured logs

1. `env PORT= ./bin/api` (set but empty) — what happens, why no default 8080?
   - [owner] Should be a number, not an empty string — fails because of that?
   - [agent] Half right: `Atoi("")` fails → `PORT: strconv.Atoi: parsing "": invalid syntax`, exit 1. Missing why no default: `os.LookupEnv` returns `ok=true` for a set-but-empty variable; the default applies only when the variable is absent. Deliberate: an empty `PORT` is likely a mistake in a manifest, better fail loudly.
2. `env LOG_FORMAT=json PORT=abc ./bin/api` — error in JSON or plain text? Why?
   - [owner] Fails at line 34 (range check).
   - [agent] Wrong line: `"abc"` is not a number, so it fails earlier, at line 31 (`Atoi`); the range check (34) is for numbers like 70000. The question was the format: plain text. The logger is built from the config, and the config failed — `Load` returns at the first bad variable and never reaches `LOG_FORMAT`. No logger → `fmt.Fprintln(os.Stderr, ...)`.
3. On error, what is in the returned `Config`, and why can't `main` use a bad config by accident?
   - [owner] An empty config? Then don't the defaults apply?
   - [agent] Empty — yes; defaults — no. Defaults are set in the local `cfg` inside `Load`, but the error paths return `Config{}` (zero values: `Port: 0`, `LogFormat: ""`), not `cfg`. `main` checks `err != nil` and exits before touching `cfg`. Go convention: when `err != nil`, the other value is meaningless. Not enforced by the compiler (`cfg, _ := config.Load()` compiles) — only by the habit of checking `err` right away (and `errcheck` / `staticcheck` catch some cases).

## 2026-12-14 — 0c-5: request-logging middleware

1. A handler calls `w.WriteHeader(404)`. Which file and method actually runs, and why?
   - [owner] Didn't quite get the question; it goes to the client and to the log.
   - [agent] Result right, path missing. It runs `statusRecorder.WriteHeader` in `internal/httpapi/status_recorder.go`, because the middleware passed `rec` instead of the real `w` (`next.ServeHTTP(rec, r)`). The handler only knows "some `http.ResponseWriter`" (interface), so it cannot tell. The method stores 404 (→ log via `Status()`) and forwards to the real writer (→ client).
2. What does the client get and what is logged if `r.ResponseWriter.WriteHeader(code)` is removed from `WriteHeader`?
   - [owner] An error: it would contradict the function signature.
   - [agent] Wrong. It compiles: `WriteHeader` returns nothing, removing a call breaks no signature. The bug is in behaviour, seen today: the log says 405 (field updated), the client gets 200 (real writer never got the status, `net/http` sent the default). Caught by `TestHealth`, which checks the client's response.
3. Why does the recorder need `WroteHeader` if `net/http` ignores a second `WriteHeader` itself?
   - [owner] To know whether to add the parameter or not? Not sure.
   - [agent] Close in spirit, explanation: `net/http` ignores the second call for the client, but our method still runs and would overwrite the field → client got 202, log says 500. The flag repeats `net/http`'s own (private) flag so our copy matches what was really sent.

## 2026-12-14 — 0c-5b: recover panics

1. What happens on a panic if the `defer func() {...}()` line in `recoverPanics` is moved after `next.ServeHTTP(rec, r)`?
   - [owner] The client gets a response and nobody sees the panic.
   - [agent] Wrong. `defer` registers the function when the `defer` line runs. The panic happens inside `next.ServeHTTP`, so that line is never reached and there is no `recover`. The panic goes up past our middleware to `net/http`, which writes it to its own log (not slog) and drops the connection: the client gets no response (EOF). `logRequests` still logs the request (its `defer` is registered earlier). Without a panic the moved `defer` runs on a normal return, `recover()` gives `nil`, and nothing happens.
2. A handler does `panic("boom")` before the response starts. Which log lines appear, in what order?
   - [owner] Don't know.
   - [agent] First `panic` (ERROR, with the stack), then `request status=500`. Deferred functions run while the stack unwinds, from the inner layer outward, like nested `try/finally` in Python. The inner layer is `recoverPanics`: it logs the panic and sends 500, then returns normally. Then the outer layer, `logRequests`, runs its `defer` and logs the request with the status the recorder saw, 500.
3. What does the client get if the panic is recovered but there is neither `http.Error` nor a connection abort? Why is that worse than no middleware?
   - [owner] 200.
   - [agent] Correct: nothing was written, so `net/http` sends the default `200 OK` with an empty body. That is worse because, without the middleware, the dropped connection at least tells the client it was an error; here the client believes the request succeeded.

## 2026-12-14 — 0c-6: Dockerfile + docker compose with PostgreSQL

1. Why is our image ~9 MB while the `golang` image we build in is ~800 MB? Where does the compiler go?
   - [owner] The compiler turns everything into bytecode, after that it isn't needed.
   - [agent] Idea right, one word wrong: Go compiles to machine code for the processor, not bytecode. Bytecode (Python `.pyc`) still needs an interpreter at run time; a Go binary runs by itself. The compiler goes nowhere: it stays in the first build stage, which is thrown away. The second stage copies only the binary (`COPY --from=build`).
2. What does `docker compose exec api sh` print, and why?
   - [owner] Nothing, because the image we chose doesn't let you get inside the container.
   - [agent] Reason right, result not quite: it prints an error, `exec: "sh": executable file not found in $PATH`. Docker does allow exec; there is just no `sh` program in distroless to run. "Getting inside" a container means running a shell in it, and there is none.
3. The `padel` password is in the public repo. Why is that acceptable here, and when isn't it?
   - [owner] Because it's a test project, like the database, so it's fine here.
   - [agent] Right, plus the technical reason: the port is published on `127.0.0.1`, so only your own machine can connect, and the DB holds no real data. Not acceptable anywhere others can reach the database or the data is real (a shared server, the cloud). There the password never goes into git; the stages for Kubernetes and AWS use their secret stores for it.

## 2026-12-15 — Go basics, lesson 1: variables, types, `:=` vs `=`, zero values

1. What values do `var count int`, `var title string`, `var ok bool` have, and why?
   - [owner] `count` is 0, `title` is an empty string, `ok` is false.
   - [agent] Correct. Unassigned variables get the zero value of their type; Go has no `None` for `int` or `string`.
2. `x := 7; y := 2; z := x / y`: what is `z` and its type? How to get `3.5`?
   - [owner] 3; convert them to `float64`.
   - [agent] Correct; the type of `z` is `int` (both operands are `int`, so the fractional part is dropped). Fix: `float64(x) / float64(y)`. Trap: `float64(x / y)` gives `3`, because the division happens first, in `int`.
3. [owner asks] How does `port, err := strconv.Atoi(v)` get two variables from one call?
   - [agent] `Atoi` returns two values (lesson 2). `err` is `nil` on success; on `"abc"` the number is `0` and `err` is `strconv.Atoi: parsing "abc": invalid syntax` (checked with `env PORT=abc go run ./cmd/api`).
4. [owner asks] `float64` vs `float32`; what if the lesson function returns `float32`?
   - [agent] 8 vs 4 bytes, ~15–16 vs ~7 significant digits; Python `float` is `float64`, the default in Go. With `float32` the lesson file compiles, but the test does not: `math.Abs` takes `float64` and Go will not convert `float32` to it on its own.

## 2026-12-15 — Go basics, lesson 2: functions, multiple return values, errors as values

1. `hours, _ := ParseHours(s); return hours * 40, nil`: what does `PriceFromText("abc")` return, and why is it dangerous for a booking service?
   - [owner] The error is silently skipped; with a booking it looks like everything went fine.
   - [agent] Correct; the exact result is `0, nil`: on error `ParseHours` returns `0`, so the price is `0` with no error, a free booking that looks valid. `_` throws the error away, and Go does not raise it on its own.
2. What happens with `x := SplitBill(100, 3)`?
   - [owner] An error; you have to take both values explicitly.
   - [agent] Correct, and it is a compile error: `assignment mismatch: 1 variable but SplitBill returns 2 values`. Wording: these are not parameters but variables that receive the results: `each, rest := ...` or `each, _ := ...`.

## 2026-12-15 — Go basics, lesson 3: structs and methods

1. `c := Court{Name: "Court 3"}`: what are `c.PricePerHour`, `c.Indoor`, `c.Price(2)`?
   - [owner] 0 and false; `c.Price(2)` should be an error, parameters can't be called like that?
   - [agent] First two correct. `c.Price(2)` is `0`, no error: `Price` is a method (`func (c Court) Price`), not a field; `PricePerHour` is the field. No parentheses → field (`self.price_per_hour`), parentheses → method call (`self.price(2)`). It runs `0 * 2`. Checked with `go run`: `0 false 0`.
   - [owner] Mistook `Price` for a field; now clear: hours × rate, and the rate is `0` because it was not set.
2. `func (c Court) Rename(name string) { c.Name = name }`, then `c := Court{Name: "Court 1"}; c.Rename("Center")`: what is `c.Name`?
   - [owner] Where does `Rename` come from? Its scope is inside the method, so not sure what happens.
   - [agent] The question was unclear: `Rename` was a hypothetical method added in the question itself. The scope intuition is the right track: with a value receiver the method gets a copy of `c`, changes the copy, and the copy is dropped on return. `c.Name` stays `"Court 1"` (checked: inside the method `Center`, after it `Court 1`). No compile error, and `go vet` says nothing either. Fix: pointer receiver `(c *Court)`, lesson 4.

## 2026-12-15 — Go basics, lesson 4: pointers `*` and `&`

1. `a := NewCourt(...); b := a; b.Rename("Center")` and `x := Court{...}; y := x; y.Rename("Center")`: what are `a.Name` and `x.Name`?
   - [owner] `a` changes, `x` does not: `y := x` copies, while `b := a` copies the same address.
   - [agent] Correct: `a.Name == "Center"`, `x.Name == "Court 1"`. `y.Rename` gets `&y`, the address of the copy.
2. `var c *Court; c.Rename("Center")`: what happens?
   - [owner] The name changes.
   - [agent] Wrong. `var c *Court` holds the zero value of a pointer, `nil`: no `Court` exists. `Rename` runs `c.Name = name`, which goes to address nil → panic `invalid memory address or nil pointer dereference` (checked with `go run`; the stack trace names `main.(*Court).Rename` and the line). It compiles fine. Python analog: `AttributeError: 'NoneType' object has no attribute 'name'`. Guard: `if c == nil`, or create it: `c := &Court{}` / `NewCourt(...)`.

## 2026-12-15 — Go basics, lesson 5: interfaces and embedding

1. Without its own `Price` (fields kept), does `Total(m, coach, 2)` compile, and what does it return (court 40/h, discount 10, coach 30/h)?
   - [owner] It compiles, but `MemberCourt` can't be used as `Priced`; it is just another object.
   - [agent] Half right. It compiles, and `MemberCourt` IS `Priced`: the embedded `Court` lifts `Price` up, so the method set is complete. `Total` returns `80 + 60 = 140`: the discount is silently lost (checked on the reference with the method removed: `140, want 130`). That is why the test checks the price, not just compilation.
2. Can `Total` use `a.Name`?
   - [owner] Probably not, unless it is added to the interface, and then everyone must have it.
   - [agent] Correct: only methods of `Priced` are visible through `a`. Detail: an interface lists only methods, not fields, so it would be a method (Go style `Name() string`) — and a type cannot have a field and a method with the same name (the `Status` clash from 0c-5), so the field would need renaming.

## 2026-12-15 — Go basics, lesson 6: functions as values, closures, `defer`

1. `a := Counter(); b := Counter(); a(); a(); fmt.Println(a(), b())`: what is printed?
   - [owner] It prints 1 2, then 3 1.
   - [agent] Counting right, printing not: only `3 1` is printed (checked with `go run`). The bare `a()` calls return 1 and 2, but nothing prints them; the results are dropped. Only `fmt.Println` prints. `b` has its own `count`, so it starts at 1.
2. `defer` moved below `if fail { return ... }`: what is in `log` with `fail == true`?
   - [owner] "start end": defer runs after return.
   - [agent] Wrong: `"start "` (checked). `defer` registers the call when its line runs; the early return happens before that line, so nothing was registered and nothing runs at the end. "Runs after return" is true only for a defer already reached. Rule: put `defer` right after the thing it cleans up, before any return. Same bug as 0c-5b quiz question 1 (`defer` after `next.ServeHTTP`).

## 2026-12-15 — Go basics, finale: one `GET /health` request through the code

1. The handler never names `rec`; how does `logRequests` know the status was 200?
   - [owner] We keep the status separately in the middleware, so we can get it.
   - [agent] Direction right, mechanism missing: `logRequests` passes `rec` instead of `w` (`next.ServeHTTP(rec, r)`); the handler sees only the `http.ResponseWriter` interface, so `w.WriteHeader(200)` runs our `statusRecorder.WriteHeader`, which stores 200; `rec` is a pointer, so the middleware reads the same recorder in `defer`.
2. The log `defer` is above `next.ServeHTTP`; why does the line have the final status and the whole duration?
   - [owner] `defer` runs after the function finishes.
   - [agent] Correct: the line only registers it; the body runs on exit, after the handler, so `rec.Status()` and `time.Since(start)` are read at the end. It is above the call so that it is registered even if the handler panics.
3. `POST /health`: the handler never ran, `mux` answered 405. Why is it logged with `status=405`?
   - [owner] Because `logRequests` is outside and wraps `mux`.
   - [agent] Correct. And `mux` writes the 405 through the `w` it was given, which is our recorder, so the status is recorded the same way.

## 2026-12-16 — Go basics, lesson 7: slices and loops

1. `s := []int{1, 2, 3}; t := s[:2]; t[0] = 100; fmt.Println(s, t)`: what is printed?
   - [owner] Both change: slicing is a window, not a copy.
   - [agent] Correct. Exact output: `[100 2 3] [100 2]`.
2. Why `starts = append(starts, h)` and not a bare `append` like Python's `list.append`? What would `HourStarts(8, 11)` return without the assignment?
   - [owner] `append` probably does not change what it is given, so we must assign.
   - [agent] Half right. `append` can write into the shared array; what it cannot change is the caller's variable: it gets a copy of `{ptr, len, cap}`, so the new `len` (and new `ptr` after a move) exist only in its return value. Starting from a nil slice (`cap` 0) every `append` would allocate and drop a new array, `starts` would stay nil, the result would be `[]`. Go refuses to compile an unused `append` result.
3. A slice is passed to `Shift` by value. Why does `hours[n] = h` change the caller's slice, when in lesson 4 changing a struct passed by value did not?
   - [owner] Because the data sits in memory and we change it there.
   - [agent] Correct in essence. The copied header holds a pointer to the array, so both copies write to the same data; a struct is copied whole with its data. A slice behaves like a struct with a pointer inside (like `*Court` in lesson 4).

## 2026-12-16 — Task 1-1: free slots (`internal/availability`)

1. Hourly schedule 08:00–23:00 (15 slots), busy 09:30–09:45. How many free slots, which one is gone?
   - [owner] Restated the rule: intervals must not overlap, start of one vs end of the other.
   - [agent] Rule right, answer missing: 14 slots, 09:00–10:00 gone (09:00 < 09:45 and 09:30 < 10:00); 10:00–11:00 stays (10:00 < 09:45 is false). Phrase to remember: two intervals overlap if each starts before the other ends.
2. 2026-10-25 in Prague (clocks go back at 03:00, a 25-hour day): first slot with `midnight.Add(8 * time.Hour)` and with our `time.Date`?
   - [owner] Always 08:00, it is local time.
   - [agent] True only for our code. Checked with `go run`: `midnight+8h: 07:00 CET`, `time.Date: 08:00 CET`. `Add` counts real elapsed hours; `time.Date` names the wall-clock time. In spring the same bug gives 09:00.
3. Count check changed from `Fatalf` to `Errorf`, `FreeSlots` always returns an empty slice: what is in the output?
   - [owner] The error is printed and the test goes on.
   - [agent] Half: it goes on to `got[0]`, which panics (index out of range); a panic aborts the whole test binary, so the remaining tests do not run and the output is a stack trace. Checked with a small test. That is why the count check uses `Fatalf`.

## 2026-12-16 — Task 1-2: PostgreSQL pool and `/ready`

1. The DB accepts TCP but never answers; `curl /ready`: what and when? And without `context.WithTimeout` (Ping gets plain `r.Context()`)?
   - [owner] After the timeout it returns an error; without the timeout the error would not be caught.
   - [agent] First part right: 503 `{"status":"unavailable"}` after ~2 s, log `context deadline exceeded`. Second imprecise: no error would happen at all — `Ping` waits forever and the request hangs (curl has no default timeout) until the client disconnects and `r.Context()` is cancelled. A Kubernetes probe gives up after 1 s, but the handler keeps hanging; each probe adds one more. The timeout guarantees an answer within 2 s.
2. Someone adds a DB ping to `/health`; Kubernetes restarts a pod when `/health` fails. DB down for 5 min, 3 pods: what happens?
   - [owner] Kubernetes restarts everything when the DB falls, though the pods are not at fault.
   - [agent] Correct. Plus: restarts do not bring the DB back, and after repeated failures Kubernetes backs off (up to 5 min), so when the DB returns the pods may still be waiting and recover later than they could. Now: `/ready` 503 takes them out of traffic, they stay alive and are back on the next check (seen in the real scenario: 0 restarts).
3. `NewRouter` takes a `Pinger`; why does `NewRouter(logger, pool)` with a `*pgxpool.Pool` compile, and what does it give tests?
   - [owner] It implements the protocol; tests can swap in a test object without touching the real DB.
   - [agent] Correct: interfaces are satisfied implicitly (↔ `Protocol`), `*pgxpool.Pool` has `Ping(ctx context.Context) error`; checked at compile time. Tests use `fakePinger` and check 503 without stopping a real DB.

## 2026-12-17 — Task 1-3: migrations (golang-migrate)

1. Migration `000001` is applied; someone adds a column to `000001_…up.sql` and runs `make migrate`. Output, does the column appear, how should it be done?
   - [owner] Probably not applied, cannot say why; then again, if there are no later migrations, why not.
   - [agent] Not applied. Checked on a throwaway DB: output `no change`, no column, `schema_migrations` = `1|f`. The tool stores only the number of the last applied migration, not the file contents (no checksum), and applies files with a bigger number; "the last one" does not matter. Fresh DBs (CI, a colleague, production) would get the column and existing ones would not: schemas drift silently. Right way: new `000002_add_club_phone` (up `ALTER TABLE … ADD COLUMN`, down `DROP COLUMN`). Editing an applied migration is fine only if it exists nowhere else (`make migrate-down`, edit, `make migrate`). Same in Alembic: it stores the revision id, not the code.
2. `000002`: first statement fine, second has a typo. DB state after `make migrate`, what does the next `make migrate` say?
   - [owner] An error; `force` will be needed.
   - [agent] Right, missing the state: the whole file is rolled back (nothing from the first statement stays), `000001` is untouched, `schema_migrations` = `2|t` (dirty). The next run: `Dirty database version 2. Fix and force version.` Fix: correct the file, `force 1` (the version whose schema is really there), `make migrate` again. `force 2` would be wrong: it would mark the broken migration as applied.
3. Club 1 has two courts; `delete from clubs where id = 1`. What happens, why no `ON DELETE CASCADE`?
   - [owner] An error: a club with courts cannot be deleted.
   - [agent] Right (foreign key `courts_club_id_fkey`, seen in the real scenario). Why: CASCADE would delete the courts silently, and from stage 2 their bookings too; one wrong `DELETE` would wipe data. Without it the delete must be explicit: courts first, then the club.

## 2026-12-17 — Task 1-4: query layer (`internal/store`)

1. `GetClub(ctx, 999)`, no such club: the error text is `club 999: not found`. Why does `errors.Is(err, store.ErrNotFound)` still return true?
   - [owner] With `%w` we put the error itself in, not its text.
   - [agent] Right. The new error keeps a link to `ErrNotFound` (↔ `raise … from err`); `errors.Is` walks that chain (`Unwrap`) and compares each link with `ErrNotFound` — the same variable, not the same text. Checked with `go run`: with `%w` `Is` = true, with `%v` the text is identical but `Is` = false and `Unwrap` = nil.
2. Without the empty-zone check: a Batumi club (UTC+4) with `timezone = ''`, hours 08:00–23:00. At what Batumi time is the first slot?
   - [owner] UTC.
   - [agent] Half: the zone becomes UTC, so the first slot is 08:00 UTC = 12:00 in Batumi; the whole grid moves 4 hours later (last slot 22:00–23:00 UTC = 02:00–03:00 at night), with no error anywhere.
3. Everything in `TestMain` with `defer` and `os.Exit(m.Run())` at the end: what does not run, what is left after the tests?
   - [owner] There are two defers here, not sure how that works.
   - [agent] Explained: defers run when the function that registered them returns, last registered first (stack). `os.Exit` ends the process at once, the function never returns, so no defer runs. Checked with `go run`: normal return prints `close pool`, then `terminate container`; with `os.Exit` neither. Left behind: the PostgreSQL container (the closed pool does not matter, the OS closes sockets of a dead process). In practice testcontainers' Ryuk container removes it ~10 s after the test process disconnects; that is a safety net, not a reason to skip our cleanup. Hence `os.Exit(setup(m))`: `setup` returns, its defers run, then `os.Exit`.

## 2026-12-18 — Task 1-5a: free courts per slot (`FreeCourts`)

1. Outdoor court 4 closes at 21:00, the others at 23:00. What does `FreeCourts` give for 21:00–22:00, and what would have to change?
   - [owner] All clubs share one schedule; is there even a way to set a schedule?
   - [agent] Half: right that hours exist only per club (`clubs.opens_at`/`closes_at`, no per-court columns, no API — clubs are inserted by SQL), so this cannot be expressed today. But the function would list court 4 at 21:00 and 22:00: the grid is per club (option A's assumption), no error, wrong answer. Fixes: pass court 4 `Busy` 21:00–23:00 (closed hours as busy time, `FreeCourts` unchanged), or per-court hours and option B.
2. `availability` gets `import ".../internal/store"` to use `store.Court`. What happens, at which step?
   - [owner] Court is a struct and we use ids; some error, not sure at which step.
   - [agent] Wrong reason: it is an import cycle (`store` → `availability` → `store`), a compile error at `go build` / `vet` / `test`, before anything runs, whatever the types. Checked: `import cycle not allowed`. In Python a cycle sometimes works and sometimes fails at run time.
3. One court, busy 08:00–23:00. What does `FreeCourts` return; why does empty vs `nil` matter?
   - [owner] The court is not returned; nil is turned into an empty list, not None.
   - [agent] First half right: all 15 slots are fully busy and left out, result is an empty list. Second half reversed: `nil` is not turned into anything, it becomes JSON `null`; that is why the code creates `[]SlotCourts{}`. Checked with `go run`: `len 0, nil false`, `[]` vs `null`.
- [owner] Diff question: what does `out := []SlotCourts{}` mean — a list of empty objects? Can it be created with data? [agent] Composite literal: type, then elements in braces; `{}` = zero elements, not zero-valued ones. With data: `[]SlotCourts{{Slot: …, CourtIDs: []int64{1, 2}}}`. Compared with `var` (nil), `make(T, 0, n)` (empty, capacity n) and `make(T, n)` (n zero-valued elements — the real "list of empty objects").

## 2026-12-18 — Task 1-5b: `GET /clubs/{id}/slots?date=`

1. A bug puts court id 5 into `CourtIDs`, `names` has no 5. What is in the JSON for it? (where to look: `slots.go`, `names` map and its lookup; map part of the brief)
   - [owner] An empty value: a dictionary does not throw when the key is missing.
   - [agent] Right: `"name":""`, no panic, no error (checked: `names[5]` → `""`). Analogy corrected: Python `d[5]` raises `KeyError`; Go `m[k]` behaves like `d.get(k, "")` (zero value of the type). `name, ok := names[id]` tells a missing key from an empty name; not needed here, ids come from the same court list.
2. `GET /clubs/999/slots` without `date`, no club 999: 400 or 404? (where to look: `slots.go`, order of checks)
   - [owner] 400, it is checked first.
   - [agent] Right (checked with curl). Input is checked before the DB: a bad request costs no query.
3. Courts built by ranging over the map instead of `sc.CourtIDs`: does `free slots with courts` fail always, never or sometimes?
   - [owner] Did not understand the question or where to look.
   - [agent] The question was unclear: it should have shown the rewritten loop. Sometimes: map iteration order is random by design; 1000 traversals of a 2-court map gave `2 1` 868 times and `1 2` 132 times. The test (expects `[2, 1]`) would be nondeterministic — a flaky test, worse than a failing one. (Corrected after Codex review: the rewritten loop runs once per slot, two slots in the test, so the failure rate is not the 13% of one traversal; no exact rate claimed.) Hence the map is used only for lookups, order comes from slices.
- [owner] Diff question: what are the quoted strings after the field types (`json:"club_id"`)? [agent] Struct tags: metadata read by `encoding/json` (↔ pydantic `alias`); without a tag the Go name is used (`ClubID`); `json:"-"` hides a field, `omitempty` skips an empty one; lowercase fields are never encoded (unexported, invisible to another package); the compiler does not check tags, `go vet` does. Checked with `go run`.

## 2026-12-18 — Task 1-5c: date window and started slots

1. Server clock in UTC at 2026-12-17 22:00; a Batumi client asks `date=2026-12-17`. What is the answer? (where to look: `window.go`, `now.In(loc)`)
   - [owner] The date is in the past: in Batumi it is already the 18th.
   - [agent] Right: 400 `date is in the past`. `now.In(loc)` turns 22:00 UTC into 02:00 on the 18th in Batumi; "today" is the club's date, not the server's. Covered by the `batumiNightUTC` cases in `TestSlots`.
2. The handler calls `time.Now()` instead of taking `now`. What happens to the test "08:30: the 08:00 slot is in progress, only 09:00 shown" today and in a week? (where to look: `slots.go`, `clock` in `TestSlots`, `cmd/api/main.go`)
   - [owner] The time would come out differently and the error would probably be different.
   - [agent] Half: the direction is right, the concrete outcome is missing. The test fixes 08:30 on 2026-12-18 and expects only the 09:00 slot. Today, after 09:00 Batumi time, both slots have started: 200 with `"slots":[]`, body mismatch (before 08:00 it would show both slots — also a fail). In a week 2026-12-18 is in the past: 400 instead of 200. The result depends on when the test runs: a flaky test, then a permanently broken one. Hence the clock is a parameter: `time.Now` in `main`, a fixed time in tests (↔ `freezegun` in Python, but explicit).
3. Batumi 09:00:00 exactly: is the 09:00–10:00 slot in the answer? At 08:59:59? (where to look: `window.go`, `NotStarted`)
   - [owner] At 09:00 no, at 08:59 yes.
   - [agent] Right. `Start.After(now)` is strict: at 09:00:00 start == now, not after, so the slot counts as started and is hidden; at 08:59:59 it is still ahead. Covered by "after the last slot started: empty list" (now = 09:00).

## 2026-12-24 — Task 2-1: bookings tables, no double booking

1. Court 1 is booked 10:00–12:00. Do bookings of court 1 for 12:00–13:00 and for 09:00–11:00 go in, and why? (where to look: `000002_create_bookings.up.sql`, `booking_courts_no_overlap`)
   - [owner] One goes in, the other does not, by our logic; in the migration the check goes by the index.
   - [agent] Right, without naming which: 12:00–13:00 goes in, 09:00–11:00 is rejected (23P01), they share 10:00–11:00. The detail behind it: `tstzrange` is `[start, end)`, the end is not included, so 12:00 belongs only to the next booking. The exclusion constraint does use a GiST index to find overlapping rows.
2. One booking takes courts 1 and 2; one `UPDATE bookings SET status = 'cancelled'`. What happens to the rows in `booking_courts`, and who changes them? (where to look: `booking_courts_booking_fk`)
   - [owner] We added on update cascade.
   - [agent] Right mechanism; the result: both rows become `cancelled`, written by the DB in the same transaction, so both courts are free at once.
3. `WHERE (status <> 'cancelled')` is removed. What breaks for clients? (where to look: the last line of the constraint)
   - [owner] Cancelled bookings will not free the slots, they will count as taken.
   - [agent] Right: the time of a cancelled booking could never be sold again.
- [owner] Question: such checks usually go in code; in the DB they are not visible from the code, in code only they can be broken and the data goes bad. Which is better? [agent] Both, with different jobs: the DB holds what must never be broken, above all under parallel requests (a check in code alone is a race); the code checks input and rules that need context (opening hours, grid, date window) and turns DB errors into clear answers. Visibility: in 2-2 the code names the constraint and maps it to its own error, and tests name the rule.

## 2026-12-24 — Task 2-2: `store.CreateBooking`, a transaction by hand

1. The first insert is done, the second says "time taken", the function returns. What happens to the row in `bookings`, and which line is responsible? (where to look: `bookings.go`, `defer`)
   - [owner] `defer` is responsible, it always runs after leaving the function. It does not run only if there was a problem taking a connection from the pool.
   - [agent] Right, including the exception: when `Begin` fails, the function returns before the `defer` line, so nothing is registered (and there is nothing to undo). The row in `bookings` is undone by `ROLLBACK`.
2. The first insert goes through `s.pool` instead of `tx`. What is in the DB after a "time taken"? (where to look: the comment above the first insert)
   - [owner] A separate connection will be taken, outside this transaction.
   - [agent] Right cause; the result: that insert is committed at once by itself, `Rollback` does not touch it, so a booking without a court stays in the DB. The test compares the number of bookings before and after for this.
3. `Commit` is forgotten, the function ends with `return id, nil`. What does the caller get, what is in the DB? (where to look: `defer`, `Commit`)
   - [owner] The DB is empty, the rollback from `defer` undoes everything; probably 0 is returned.
   - [agent] DB part right. Not 0: `id` was already filled by `Scan`, so the caller gets a real-looking id and `nil`, that is "booked", for a booking that does not exist. The rolled-back id is not reused, ids may have gaps.
- [owner] Diff question: does `id` not set itself, and what status do we pass? [agent] Neither is passed: only `club_id` goes in, `RETURNING` gives back what the DB wrote (identity, `DEFAULT 'confirmed'`), `Scan` puts it into the variables in column order. Both are needed for the second insert.

## 2026-12-24 — Task 2-3: parallel bookings, goroutines

1. At the same moment: court 1 at 10:00, court 1 at 18:00, court 2 at 10:00. Who waits for whom, how does each end? (where to look: `bookings.go`, the court lock)
   - [owner] Nobody waits, one of the bookings comes back with "time taken", whichever is slower. Then: misread the question as the same court at 10:00 twice.
   - [agent] For the question as read, the outcome is right: one booked, one "time taken". As asked: all three are booked, no time overlaps. In both cases the two requests for court 1 do wait: the lock is on the court row, so its bookings queue for any time; court 2 does not wait. Waiting is not a refusal.
2. `wg.Wait()` is removed from `bookAll`. What is in `errs`, and what does the test decide? (where to look: `bookings_parallel_test.go`, `bookAll`)
   - [owner] Nothing in `errs`, or a couple of the first results at most: we do not wait for all goroutines.
   - [agent] Right. The detail: `errs` is not empty, `make` created 20 cells, all `nil`, and `nil` means "booked". Checked: the test fails with `20 bookings, want 1`.
3. The lock stays, the exclusion constraint is removed from the DB. How many of 20 requests for one time go in? (where to look: `bookings.go`, from the lock to `Commit`)
   - [owner] First did not understand which lock and what is removed (the question did not separate the two mechanisms). After the explanation: all 20 go in, there is no check in the code.
   - [agent] Right, with a hint. The lock only orders the requests, the constraint refuses. Checked with a weakened constraint: 20 bookings in every round.
- [owner] Diff questions: is `wg.Go` the goroutine, do results go into the error list, what is `make`? [agent] The `go` keyword creates a goroutine (↔ `asyncio.create_task`), `wg.Go` wraps it with the counter; a goroutine returns nothing, so each writes to its own cell `errs[i]`; `make([]error, n)` ↔ `[None] * n`.

## 2026-12-24 — Task 2-2b: `availability.BookingTime`

Club 08:00–23:00: 15 slots in the grid, numbered 0 to 14.

1. Request: tomorrow 22:00 for 2 hours. What are `first` and `last`, on which line does the function return? (where to look: `booking.go`, from `slices.IndexFunc`)
   - [owner] `first` is 22, `last` = 22 + 2 - 1 = 23, returns at the `last >= len(grid)` check.
   - [agent] The formula and the exit are right, the numbers are not: `first` is the slot's number in the list, not the hour. 08:00 is number 0, so 22:00 is 14 and `last` is 15; 15 >= 15 → `ErrPastClosing`.
2. The club changes its hours to 08:30–22:30. What does the function answer to "tomorrow 10:00, 1 hour", does the code change? (where to look: `FreeSlots` call and the search in the grid)
   - [owner] We cannot change a club's hours yet; does not know; there seems to be nothing in the code about ending on the half hour.
   - [agent] Right that there is no API for it, but the hours are data: a row in `clubs`, and 08:30–22:30 is allowed (whole hours between them, tested since 1-3). The grid starts at opening: 08:30, 09:30, 10:30…, so 10:00 is not a slot start → `ErrNotSlotStart`. No code change, that is the point of using the grid.
3. `BookingTime` gives no error, `CreateBooking` right after it says "time taken". Is it a bug? (where to look: the comment of `BookingTime`)
   - [owner] Someone else managed to book it; `CreateBooking` looks at what is in the DB, it knows nothing about `BookingTime`.
   - [agent] Right, not a bug: `BookingTime` checks the club's rules and does not look at bookings at all, so the time could also have been taken long before.

## 2026-12-24 — Task 2-4: bookings in `GET /slots`

1. Busy time is asked for 08:00–23:00. Are the bookings 07:00–08:00 and 22:00–24:00 in the answer? (where to look: `bookings.go`, the `&&` condition in `ListBusy`)
   - [owner] No, they are not within these slots.
   - [agent] Half. 07:00–08:00 is out: it ends exactly when the interval starts, and the end is not included. 22:00–24:00 is in: `&&` means "overlaps", not "lies inside", and they share 22:00–23:00. Otherwise the 22:00 slot would look free. It comes back with its full time, 22:00–24:00. Covered by `TestListBusy` (08–11 and 19–22 asked for 10–20).
2. Court 3 has no bookings. What does `booked[c.ID]` give, what does the client see? (where to look: `slots.go`, building `busy`)
   - [owner] `booked` is empty, all slots come back.
   - [agent] Right: a missing key gives `nil`, an empty list, no panic; court 3 is shown in every slot.
3. A client saw a free court at 10:00 and books it a minute later. Is success guaranteed? (where to look: tasks 2-1 and 2-3)
   - [owner] Not guaranteed: the check is in the database, for each separate request.
   - [agent] Right: `GET /slots` is a snapshot, it holds nothing for the client. Someone may book within that minute, then the answer is "time taken".

## 2026-12-25 — Task 2-5a: who books

1. User 999999 does not exist. On which line of `CreateBooking` does it come out, and what happens to the court lock? (where to look: `bookings.go`, from `defer` to the first `INSERT`)
   - [owner] At the error return after `INSERT INTO bookings`; `bookingError` finds `bookings_user_fk` and gives `ErrUnknownUser`.
   - [agent] Right about the place. The lock was not answered: the deferred `Rollback` runs on this return, ends the transaction, and the court is free for others.
2. The user does not exist and the court is taken at that time. Which error? (where to look: `bookings.go`, the order of the two `INSERT`s)
   - [owner] `ErrNotFound`: it comes earlier, before the user is checked by the insert; we look whether there is such a booking.
   - [agent] No, `ErrUnknownUser`. The first `SELECT` looks for the court, not for a booking: the court exists, so there is no `ErrNotFound`. Then `INSERT INTO bookings` fails on the user; the overlap would be found only by the second `INSERT`, which is not reached. Right in the idea that the first failed check decides. Test case added.
3. After 2-5b Boris sends `X-User-ID: 1`. Whose booking is it, and what is missing: identification, authentication, authorization? (where to look: the brief, option A)
   - [owner] Authentication and authorization: we only see that it is user 1, not that it is really them or that they have the rights.
   - [agent] Right: the booking is Anna's. Authentication is the main gap; authorization ("only your own booking") comes with cancelling in 2-7, and means nothing while anyone can name any user.
- [owner] Asked whether one-letter names like `b` are normal in Go and hurt readability. [agent] Normal for a small scope and for customary names (`s`, `w`, `r`, `t`); `CreateBooking` is about 55 lines, too long for `b`. [agent → owner] Renamed to `req`.

## 2026-12-25 — Task 2-5b: `POST /clubs/{id}/bookings`

1. One client sends `"hours": 0`, another does not send `hours`. What does each get, at which step? (where to look: `readBooking`, the `BookingTime` call, `booking.go`)
   - [owner] At first they look the same, but 0 is not `nil`: not sent → "hours is required", 0 gets to the check of the hours and fails there.
   - [agent] Right, worked out from the pointer. Both are 400; the texts differ: "hours is required" before any query, "a booking is 1 to 3 hours long" after the club is loaded. The decoder leaves the pointer `nil` when the field is absent and points it at 0 when 0 is sent.
2. User 999 asks for 03:00, when the club is closed. 400 or 401? (where to look: the order of calls in `createBooking`)
   - [owner] 401, `requestUser` is checked first.
   - [agent] No, 400 "no slot starts at this time" (checked with `curl`). `requestUser` checks only the form of the header, and 999 is a good number. That there is no such user is found by the foreign key in `CreateBooking`, which is not reached.
3. The booking is stored, the answer is lost, Anna sends the same request again. What does she get and think? (where to look: the `ErrTimeTaken` case)
   - [owner] 409, and she understands that the booking was already made.
   - [agent] 409 is right. But the text is the same as when somebody else took the time, so she cannot tell and may book another time: two bookings. This is what the idempotency key of 2-6 is for.
- [owner] Surprised that most of the code is error handling, very unusual. [agent] In Python the same outcomes exist, but they are hidden in exceptions, pydantic and FastAPI's handlers; in Go each is a visible `if err != nil`.

## 2026-12-25 — Task 2-6: idempotency key

1. Anna booked 10:00, the answer was lost, the repeat is sent at 10:01. What does she get? And if the look-up by key came after `BookingTime`? (where to look: `createBooking`, from the first `BookingByKey` to `BookingTime`)
   - [owner] 201 and the booking. If it came after, an error that the time is already taken.
   - [agent] The first part is right. In the second it is an error, but another one: 400 "this time has already started". `BookingTime` compares with the clock and does not look at bookings, and "taken" comes only from `CreateBooking`, which is not reached.
2. Anna got 409, a minute later Boris cancels, and her app repeats the request with the same key. What happens? (where to look: `CreateBooking`, from the deferred `Rollback` to the second `INSERT`; `TestIdempotencyKey`)
   - [owner] 201: cancelled bookings are not looked at; the unique constraint does not matter, Boris is another user.
   - [agent] Right. The missing half: why Anna's own key is free. Her first request did insert a row with the key into `bookings`, but the second `INSERT` failed and the `Rollback` removed that row with its key.
3. The app makes a new key for every attempt. The answer is lost, it repeats. What does Anna get, does the protection help? (where to look: the brief)
   - [owner] It does not help, 409, the slot is taken.
   - [agent] Right: for the server a new key is a new intention. The key works only if the client keeps it for the repeat.
- [owner] Asked whether `NewBooking` can be built in the handler and passed to `CreateBooking`, and whether the structure is called `id`. [agent] It is built right in the argument of the call, without a name; `id` is the result, the number of the booking; inside the function the structure is `req`.

## 2026-12-25 — Task 2-6b: `GET /bookings`

1. It is 12:00. Anna has bookings 10–12, 11–13 and 13–14. Which does she see? (where to look: the `WHERE` of `ListUserBookings`)
   - [owner] The second and the third, not 10–12.
   - [agent] Right: `ends_at > now`. 10–12 ends exactly now, so it is over; 11–13 is still running.
2. The index columns are swapped: `(idempotency_key, user_id)`. Is the protection from repeats still there? Is `GET /bookings` still fast? (where to look: the brief, the phone book)
   - [owner] No. Does not see how an index on two columns is better than one on `user_id`: the key is not even in the query.
   - [agent] The protection stays: a pair is unique in any order. `GET /bookings` gets slow, there "no" is right. And the doubt is right too: for this query the index is not better than a plain one on `user_id`, the key gives nothing here. It is just already there for the protection from repeats, so a second index would only cost space and time on every insert. Both columns are used by `BookingByKey`.
3. Why the second query, `SELECT EXISTS`, and why not always? (where to look: the end of `ListUserBookings`)
   - [owner] If nothing was found, we check whether there is such a user at all.
   - [agent] Right. If something was found, the user exists for sure: the foreign key does not allow a booking without one.
- [owner] Asked whether `rows.Scan` writes the data into `err`. [agent] No, into the variables whose addresses it gets (`&b.ID`), by the order of columns; it returns only the error. [owner] Confusing that the result is written implicitly, inside the arguments. [agent] A hint for reading: `&` in arguments usually means "the result goes here", also in `json.UnmarshalRead` and `errors.As`.

## 2026-12-25 — Task 2-7: cancel a booking

1. The `UPDATE` changed no rows. What reasons are possible, and how does the code tell them apart? (where to look: `CancelBooking`)
   - [owner] The check after the `UPDATE`: if nothing changed, two variants are possible.
   - [agent] Right for a booking that was found: already cancelled (fine, returned as it is) or too late (`ErrTooLate`), told apart by the status. Two more reasons are caught earlier, when the booking is read: the user has no such booking (missing or somebody else's, `ErrNotFound`), or there is no such user (`ErrUnknownUser`, by `checkUser`).
2. Why does a repeated cancel need no `Idempotency-Key`, and a repeated booking does? (where to look: the condition on `status`, the brief of 2-6)
   - [owner] This request is idempotent already: a repeat does not change the state on the server.
   - [agent] Right. The booking is named by its id, so "cancel number 15" twice is the same thing; "book a court" twice may be two wishes.
3. The `UPDATE` changes only `bookings`, the busy time is in `booking_courts`. Why is the court free? (where to look: migration `000002`, the foreign key)
   - [owner] Because of `ON UPDATE CASCADE`.
   - [agent] Right: the database copies the new status to `booking_courts`, and the exclusion constraint and `ListBusy` skip cancelled rows.

## 2026-12-25 — Task 2-8: `GET /clubs`

1. `latitude = 41.6`, `longitude` is `NULL`. Does `clubs_longitude_range` let the row through? Which check stops it and why? (where to look: `migrations/000005_add_club_address.up.sql:10-15`)
   - [owner] `clubs_point_both_or_none` returns an error.
   - [agent] Right. The part not answered: `clubs_longitude_range` lets it through, because `NULL BETWEEN -180 AND 180` is `NULL`, and a `CHECK` refuses only `false`. `IS NULL` always gives true or false, so `(latitude IS NULL) = (longitude IS NULL)` is `false` here.
2. `lat, lon` in `scanClub` are `float64`, not `*float64`. What happens to a club without a point? Why is "let it be 0, 0" bad? (where to look: `internal/store/store.go:61`, `:75`, `internal/httpapi/clubs_test.go:40`)
   - [owner] Zeros are passed and the coordinates become 0, 0; that is the pole or something like it, a wrong place.
   - [agent] Half right. There are no zeros: pgx refuses to put `NULL` into a `float64`, `Scan` returns an error, and the whole list answers 500 (checked by running it). Why 0, 0 is bad is right: it is a real place, though not a pole but the ocean off West Africa, where the equator meets the Greenwich meridian. The client could not tell "not known" from it.
3. Why `id` in `ORDER BY name, id`? (where to look: `internal/store/store.go:96`)
   - [owner] Probably to separate clubs with the same name.
   - [agent] Right: without `id` the order of equal names is not defined and may change from request to request.

## 2026-12-25 — Task 3-1: several courts at once

1. Anna asks for courts `[1, 2]`, Boris for `[2, 1]`, the same time. Anna locked court 1 first. What is Boris doing at this moment and what does he get in the end? (where to look: `internal/store/bookings.go:78-86`)
   - [owner] His courts are sorted by id, and he gets nothing: `ErrNotFound`.
   - [agent] Half right. The order by id is right: he starts with court 1 too and waits, holding nothing. The error is another one: the courts exist, so after Anna's commit he locks both, and his insert into `booking_courts` breaks `booking_courts_no_overlap` → `ErrTimeTaken` (409). `ErrNotFound` means the club has no such court. If Anna's transaction is rolled back, Boris books.
2. Courts 2 and 3 are asked for, court 3 is busy. Which query returns the error, and what happens to the row already in `bookings`? (where to look: `defer` with `Rollback` in `CreateBooking`, lines 107-115)
   - [owner] The insert returns an error, the row is undone by the rollback.
   - [agent] Right. It is the second insert, into `booking_courts`; court 2 is not booked either.
3. No `ORDER BY id`, the lock stays. Can a court be sold twice? What can break? (where to look: lines 78-84, the brief)
   - [owner] A deadlock is possible, a double booking still is not.
   - [agent] Right: the exclusion constraint guards against double booking, the order of locks only against deadlocks.

## 2026-12-25 — Task 3-2a: all courts of a booking

1. Anna has one booking of courts 1 and 2. `c.id` is added to `GROUP BY`. What does she see in `GET /bookings`? (where to look: `internal/store/bookings.go:178-192`, the brief)
   - [owner] Two bookings, because the grouping is by court.
   - [agent] Right: two entries with the same booking id, one court in each.
2. Court 1 is called "Court 1", court 2 is called "Court 0". The second `array_agg` has `ORDER BY c.name`. What is wrong in the answer? (where to look: `internal/store/bookings.go:184`, the loop at line 204)
   - [owner] Ids and names are sorted by different things, and we pair them by index, so a name does not belong to its id.
   - [agent] Right. There is no error, the answer is just wrong: court 1 is called "Court 0".
3. `QueryRow` takes only the first row. What would cancelling a booking of two courts return with the old query, without grouping? Would both courts be free? (where to look: `CancelBooking`, the `UPDATE`, then the reading)
   - [owner] Only one court of the two would be cancelled.
   - [agent] Not right: both would be free, only the answer would show one. The `UPDATE` changes the booking as a whole and `ON UPDATE CASCADE` copies the status to all its courts; the reading comes after and changes nothing.

## 2026-12-25 — Task 3-2b: a list of courts in `POST`

1. `slices.Sort` is removed from `readBooking`. Anna books `[2, 1]`, 201, the answer is lost, she sends exactly the same request with the same key. What does she get? (where to look: `internal/httpapi/bookings.go:105`, `BookingByKey`, `internal/store/bookings.go:154`)
   - [owner] An error that the courts are already taken.
   - [agent] An error, but another one: 400 "this Idempotency-Key was used for another booking". The key is looked up before booking; the database gives `[1, 2]`, the request says `[2, 1]`, `slices.Equal` says "different". `CreateBooking`, the only place of "already taken", is not reached.
2. Anna asks for `[1, 2]`, 409, court 2 is busy. She sends `[1, 3]` with the same key, both are free. 201 or 400? (where to look: `CreateBooking`, where the key is stored and what `Rollback` does)
   - [owner] The key is unique for the user, so the old booking is returned with 201.
   - [agent] 201 is right, but it is a new booking of courts 1 and 3. There is no old one: the first request was refused, `Rollback` removed the row of `bookings` together with the key, and the key is free again.
3. No `court_ids` at all and `"court_ids": []`: what is the difference for Go, which error does the client get? (where to look: the comment above `bookingRequest`, `readBooking`)
   - [owner] Without the field the error comes from the check of the JSON, with an empty list at the moment of booking.
   - [agent] The first is right. The second is also refused in `readBooking`, before any query: not sent is `nil`, "court_ids is required"; sent empty is a slice of length 0, "must have at least one court". Both are 400. `CreateBooking` has its own check (`ErrBadCourts`, 3-1), a second line of defence that a request over HTTP does not reach.

## 2026-12-25 — Task 4-1a: hold a court for 15 minutes

1. Anna held court 1 until 12:15 and did not pay. Nobody needed the court until 13:00. What is the status of her booking in the database at 13:00, and what does `GET /slots` show? (where to look: `ListBusy`, `internal/store/bookings.go:343`)
   - [owner] `held`; it changes only when somebody tries to book. Not sure whether `GET /slots` changes the status, it should not; it shows this time as free.
   - [agent] Right, also the doubtful part: `ListBusy` is only a `SELECT`, it compares `held_until` with the clock and writes nothing.
2. The call of `expireHolds` is removed from `CreateBooking`. At 12:20 Boris sees court 1 free and books it. What does he get, and what refuses him? (where to look: the end of `migrations/000006_add_holds.up.sql`)
   - [owner] The check of the booking's status: a booking in the status `held` cannot be taken.
   - [agent] Right that the status decides, but no Go code checks it: the exclusion constraint `booking_courts_no_overlap` refuses the insert into `booking_courts`, because it counts `held` as taken and does not see the time. Boris gets 409, and so does everybody after him: the court looks free and cannot be booked.
3. Boris asks for courts 1 and 3. Court 1 has Anna's overdue hold, court 3 is paid by Vera. What does Boris get, and what is the status of Anna's booking? (where to look: `internal/store/bookings.go:98`, the `defer` with `Rollback`)
   - [owner] An error already when the courts are checked for being free; Anna's status does not change.
   - [agent] The result is right, the way is not. Nothing checks beforehand whether the courts are free: the first `SELECT` only locks their rows. `expireHolds` does make Anna's booking `expired`, then the insert into `booking_courts` fails on court 3, and `Rollback` undoes everything, so Anna's booking is `held` again, still overdue.

## 2026-12-25 — Task 4-1b: `held_until` in the answers

1. `Truncate` is removed. Anna sends `POST`, loses the answer and repeats it with the same key. How does the second answer differ from the first, and does the booking break? (where to look: `internal/httpapi/bookings.go:64`, 125, 161)
   - [owner] By fractions of a second, if the answer was sent quickly; the booking does not break.
   - [agent] Right, except that the speed does not matter: a repeat does not count the hold again, it reads the stored end. Even 10 minutes later the difference is the same, less than a microsecond: the digits PostgreSQL does not store.
2. Anna has paid, the booking is `confirmed`, `held_until` stays in the database. Why does the client not see it? (where to look: `heldUntil`, `internal/httpapi/bookings.go:60`)
   - [owner] It is shown only if the status is `held`.
   - [agent] Right: for any other status `heldUntil` returns `nil`, and `omitempty` drops the field.

## 2026-12-25 — Task 4-2a: background worker

- [owner] Diff question: so a goroutine is started every 10 seconds? [agent] No, once, at the start of the service. It lives as long as the service and wakes up every 10 seconds (↔ one `asyncio.create_task` with `while True` inside), so two passes never run at the same time.

1. The word `go` is removed before `worker.Run`. What happens to the API? (where to look: `cmd/api/main.go:50` and below, `internal/worker/worker.go:27`)
   - [owner] The API does not start, everything hangs on the worker.
   - [agent] Right: `Run` never returns, so `net.Listen` below is not reached and the port is not even open. The worker itself works.
2. A panic in a pass: what happens now, and what without `recover`? (where to look: `internal/worker/worker.go:34-36`)
   - [owner] Now a line in the log, otherwise the main service would fall.
   - [agent] Right. And after the line in the log the next pass runs as usual: `recover` is around one pass, not around the loop.
3. Boris is booking and expires Anna's overdue hold, his transaction is not finished. The worker wakes up. What does it do with Anna's hold, and if Boris rolls back? (where to look: `ExpireOverdueHolds`, `internal/store/bookings.go`)
   - [owner] Skips it, because Boris has locked it.
   - [agent] Right. The second half was not answered: after a rollback the hold is `held` again and not locked, and the next pass, at most 10 seconds later, expires it.

## 2026-12-25 — Task 4-2b: graceful shutdown

1. The worker is in the middle of a pass, SIGTERM comes. Is the pass cut or finished? (where to look: `internal/worker/worker.go:26-40`)
   - [owner] Finished, the worker sees the signal only after it.
   - [agent] Right: during a pass it is not in `select`. The second half of the reason: the query has its own context, not the one of the stop, otherwise the signal would cut it.
2. `stopTimeout` is 30 seconds instead of 8, a client is stuck in the middle of a request, `docker compose stop`. What happens, and why is it worse? (where to look: the comment above `stopTimeout`, `cmd/api/main.go`)
   - [owner] Docker cuts everything after 10 seconds, no clean stop.
   - [agent] Right: SIGKILL cannot be caught, exit 137. The worker and the pool are not closed, and the log does not say why.
3. Why is the database closed last? (where to look: the end of `run`, `cmd/api/main.go`)
   - [owner] The commits and rollbacks must be done first.
   - [agent] Right. More exactly: `pool.Close` lets the connections in use finish, but gives no new ones. A request that has not reached its next query yet would get an error, and the client a 500.

## 2026-12-25 — Task 4-3a: price and sum

1. Anna books 3 courts for 1 hour at 40. Which sum is stored? A minute later the price is 60 and Anna opens her bookings: which sum must she see, and where from? (where to look: `internal/store/bookings.go:101-111`)
   - [owner] The price of the booking stays, it is taken from the booking and gets there when the booking is made. The price itself is kept with the club.
   - [agent] Right. The number was not named: 3 × 1 × 40 = 120.
2. `perHour` is `int64` instead of `*int64`. What happens when somebody books in a club without a price? (where to look: the same lines; a similar question was in 2-8)
   - [owner] There will be 0 instead of `NULL`.
   - [agent] No, the same mistake as in 2-8: `Scan` does not turn `NULL` into 0, it returns an error. The client gets 500 instead of the clear 409. For later review.
3. What does `clubs_price_both_or_none` protect from? (where to look: `migrations/000008_add_price.up.sql`)
   - [owner] From a price without a currency and the other way round.
   - [agent] Right: "40" without a currency cannot be charged, nobody knows 40 of what.

## 2026-12-28 — Task 4-3b: price in the API

1. Anna booked for 160 and lost the answer. The club raised the price, Anna repeated the `POST` with the same key. Which sum does she see, and does the request reach the line that calculates the sum? (where to look: `internal/httpapi/bookings.go`, what happens before `CreateBooking`; `internal/store/bookings.go:112`)
   - [owner] The old sum: there is an idempotency key, and the booking is already in the database with its first price.
   - [agent] Right. The second half was not answered directly: no, `BookingByKey` finds the booking and the handler answers before `CreateBooking`.
2. The handler used to calculate "now + 15 minutes" itself, now it takes `held_until` from the database. What could go wrong the old way if somebody changed the time only in `CreateBooking`? (where to look: `RETURNING id, held_until`, `internal/store/bookings.go:124`)
   - [owner] The time of all the current bookings would change too.
   - [agent] No: `held_until` is a moment stored in each booking, like the sum, so old bookings keep theirs. The danger is a wrong answer: the database holds for 10 minutes, the first answer promises 15, and a repeat says 10. For later review.
3. Anna has five bookings, one without a sum (`NULL`). `amount *int64` in `scanUserBooking` becomes `int64`. What does `GET /bookings` show? (where to look: `scanUserBooking` and `ListUserBookings`, `internal/store/bookings.go`)
   - [owner] Probably a 500.
   - [agent] Right, and for the whole list: one row that cannot be read hides the four good ones too. The mistake of 2-8 and 4-3a is corrected.

## 2026-12-28 — Task 4-4a: a link to the payment page

- [owner] Diff question: can a `switch` choose nothing and go on? [agent] Yes, without `default` it does nothing (↔ `match` without `case _`). In `payBooking` every `case` is a reason to refuse, so "nothing chosen" means "can be paid".

1. Anna pressed "Pay" twice. How many pages does Stripe create, and why? (where to look: `internal/payment/payment.go:82`)
   - [owner] One, because we use an idempotency key.
   - [agent] Right: the key is made from the booking, so it is the same both times, and Stripe answers with the page it has already made.
2. Stripe hangs. What does Anna get, after how many seconds, and what happens to her booking? (where to look: `internal/httpapi/payments.go:42` and 77)
   - [owner] A cancel after the 5 second timeout, she sees an error about the payment. There is a retry too, apparently if we have reached Stripe. The booking has already been made by then.
   - [agent] Right: 502, the booking stays held until `held_until`, she can try again. About the retry: our library makes it, not Stripe, after a quick failure (a 500 or a broken connection, also when Stripe was not reached). If Stripe hangs, the 5 seconds are over and there is no retry.
3. The call to Stripe is moved into the transaction of `CreateBooking`, Stripe thinks for 4 seconds. What happens to Boris, who books the same court for another time? (where to look: `internal/store/bookings.go`, "Lock the court rows")
   - [owner] The court is locked and nobody can book anything on it.
   - [agent] Right. More exactly: Boris is not refused at once, he waits for the lock, though his time is free. His own limit is 3 seconds (`bookingTimeout`), so he may get a 500. Other courts and the grid work as usual.

## 2026-12-28 — Task 4-4b: the page is stored in the booking

1. Stripe has made the page, the database does not answer. Why does Anna get an error and not the link we already have? (where to look: `internal/httpapi/payments.go:84-89`)
   - [owner] We save to the database first and answer after that. If the database is down, the user gets a 500.
   - [agent] Right about the order. The reason for it: a page whose id we did not store cannot be closed later, and Anna could pay for a court she no longer has.
2. After this error Anna presses "Pay" again. Is there a second page at Stripe? (where to look: `SetIdempotencyKey`, `internal/payment/payment.go`)
   - [owner] No, we find the same page.
   - [agent] Right. It is Stripe that finds it, by the idempotency key: our database knows nothing about the page yet.
3. `case b.PageURL != ""` is moved to the top of the `switch`. Anna got the link, cancelled the booking and pressed "Pay" again. What does she see, and why is it bad? (where to look: `internal/httpapi/payments.go:46-69`)
   - [owner] The link is checked only after all the errors. This way we skip the cases where the booking is paid or cancelled and answer OK at once.
   - [agent] Right: 200 with the link instead of 409. It is bad because she can pay for a cancelled booking, and the court may already be Boris's.

## 2026-12-28 — Task 4-4c: the worker closes payment pages

1. The worker has closed the page at Stripe, and the service crashed before the mark in the database. What happens after the restart? (where to look: `internal/worker/worker.go:94-105`, `internal/payment/payment.go:105`)
   - [owner] It takes the page again, tries to close it, gets an error from Stripe and understands from it that the page can be marked closed.
   - [agent] Right. More exactly: the error alone is not enough, a paid page gives the same one. So we ask Stripe for the status: `expired` → mark it, `complete` → `ErrPaid`.
2. And in the other order: the mark first, then Stripe, a crash in between? (where to look: the same lines)
   - [owner] The payment would hang at Stripe, and in the database it would be cancelled.
   - [agent] Right: the page is open, and the worker never takes it again, because it is marked. Anna can pay until Stripe closes the page itself.
3. The first of three pages is not closed, Stripe returned an error. What happens to the other two, and what changes with `return` instead of `continue`? (where to look: `internal/worker/worker.go:101`)
   - [owner] They are tried too. With `return` only one is closed and that is all, the code does not go on.
   - [agent] Right about `continue`. With `return` not one but none is closed: the first has failed, the others are not reached. And the next pass begins with the same page, so they wait as long as it fails.

## 2026-12-28 — Task 4-5: webhook

1. A stranger knows the number of their booking and sends us `POST /stripe/webhook` "the booking is paid". What stops them? (where to look: `internal/payment/event.go:30-41`)
   - [owner] The webhook will not match.
   - [agent] Right, if this is about the signature: it is made from the body and the secret `whsec_...`, which only Stripe and we know. A real event cannot be changed either: another body needs another signature.
2. The database is down, we answer 500. What if we answered 200? (where to look: `internal/httpapi/webhook.go:57-64`)
   - [owner] Stripe would not send the webhook again, and the event would be lost.
   - [agent] Right. For Anna: the money is taken, and in 15 minutes the hold expires.
3. Why 200 for an expired booking, though we could not confirm it? (where to look: `internal/httpapi/webhook.go:59`)
   - [owner] Probably the worker has already handled it.
   - [agent] No. The worker has only expired the booking, nobody has handled the money. 200 means "received, do not send again": the booking stays expired however many times the event comes. 500 is for what may pass by itself, like a database that is down. For later review.

## 2026-12-29 — Task 4-6a: a late payment gives the court back

1. Anna paid for courts 1 and 2, but her hold has expired. Boris holds court 2 for this time, court 1 is free. What does Anna get, and who decides: our code or the database? (where to look: `internal/store/bookings.go:482-492`)
   - [owner] The database decides, Anna will see only court 1.
   - [agent] Right about the database. Wrong about the court: Anna gets nothing, all or none. The status belongs to the whole booking, one `UPDATE` moves both courts, and if one is refused, the whole `UPDATE` is undone. Then all the money goes back. For later review.
2. The booking cannot be given back, we write "refund it" and answer Stripe 200. Why not 500, Anna has a problem? (where to look: `internal/httpapi/webhook.go:55-67`)
   - [owner] Otherwise Stripe sends one more webhook, and we do not need it.
   - [agent] Right (the weak spot of 4-5). We do not need it because a repeat changes nothing: the refund is our work, not Stripe's.
3. A late payment of Anna and a new booking of Boris for the same courts come together. What can happen if Anna locks 1 → 2 and Boris 2 → 1? (where to look: `internal/store/bookings.go:88-96`, `:452-457`)
   - [owner] A deadlock.
   - [agent] Right. PostgreSQL notices it in about a second and stops one of the two with an error. With one order for everybody the second one just waits.

## 2026-12-29 — Task 4-6b: the worker refunds

1. Stripe has returned the money, and the service crashed before `refunded_at` was written. What does the worker do after the restart, and how many times does Anna get the money? (where to look: `internal/worker/worker.go:136-152`, `internal/payment/payment.go:144-149`)
   - [owner] I think we check in Stripe before returning anything. Anna gets the money once. And there is an idempotency key on the refund.
   - [agent] Right: once, and because of the key. One correction: we do not check first, we simply ask again. Stripe recognises the key and gives the old answer; if it has forgotten the key, it answers `charge_already_refunded`, and we take it as done.
2. Boris has court 2, so we wrote down the debt to Anna. Before the refund Boris cancels, and the event about the payment comes again. Does Anna get the courts, and how much money? (where to look: `internal/store/bookings.go:532-536`)
   - [owner] Did not understand the question: a wild situation, very unlikely.
   - [agent] The question had too many steps. The answer: no courts, all 160 GEL. The debt is final, or she would get both the courts and the money. For later review, in a simpler form.
3. The database went down while we were writing the debt. What does the webhook answer, and why not 200? (where to look: `internal/store/bookings.go:464-469`, `internal/httpapi/webhook.go`)
   - [owner] Probably 500, to get the event again later and write everything correctly.
   - [agent] Right.

## 2026-12-29 — Task 4-7: the refund on a cancel

1. Why are the status and the debt written by one `UPDATE`, not two in a row? What happens to Anna if the service crashes between the two? (where to look: `internal/store/bookings.go:567-580`)
   - [owner] The status may change and the time not. Then, probably, there will be no second request of this kind when the database is up again, the worker will not take the task and will not return the money.
   - [agent] Right. The worker looks only at `refund_needed_at`, and it is empty. A second cancel does not help: the booking is `cancelled` already, the `UPDATE` does not touch it.
2. Anna cancelled a paid booking, and Stripe is down at this moment. What does she see in the answer, and what happens to the money? (where to look: `internal/store/bookings.go:575`, `internal/worker/worker.go:136-152`)
   - [owner] The status will be `pending` until Stripe is up.
   - [agent] Right, with one detail: `pending` is the field `refund`, the status of the booking is `cancelled` at once and the court is free. The worker tries again on its next passes and returns the money when Stripe is up.
3. The court became free after we wrote down the debt to Anna. Why can she not get the court too? (where to look: `internal/store/bookings.go:539-544`)
   - [owner] Did not understand the question: what "wrote down the debt" means and which court; do we lend money?
   - [agent] The word was bad: the debt is ours, we owe Anna her money (`refund_needed_at` is filled). The answer: the worker may have returned the money already, and with the court she would play for free. For later review, without the word "debt".

## 2026-12-30 — Task 5-1a: waiting list, database and store

1. Anna is in the list for 19:00, then Boris. Anna sends the same request again by accident. Who is the first now? (where to look: `internal/store/waiting.go:43`, `migrations/000012_create_waiting_list.up.sql:18`)
   - [owner] Did not answer it, asked to explain the query first, and then why `DO UPDATE` and not `DO NOTHING`: is it because of the `id`?
   - [agent] Yes, because of the `id`: with `DO NOTHING` a repeat returns no row. The answer (Anna, her row and `id` stay) was given in the explanation, so it does not count. For later review.
2. One court. Boris holds it for 19:00, has not paid, his 15 minutes are over, the status is still `held`. Anna asks for a place at 19:00. What is the answer? (where to look: `internal/store/waiting.go:58`)
   - [owner] The slot is free, `free` is true; because of the line `bc.status IN ('held', 'confirmed')`.
   - [agent] Right about the result: Anna is refused with `ErrCourtFree`. Wrong line: by the status alone the court would be taken, `held` is in that list. The next line decides, `b.held_until > $4`: the hold is over. For later review.
3. Court 1 is taken 14:00-15:00, court 2 15:00-16:00. Anna wants 14:00-16:00. A place in the list or a refusal? (where to look: `internal/store/waiting.go:54`)
   - [owner] She can play an hour on one court and move to the other: for the business it works, she should be able to book it. But the courts are free anyway, why does she not book them this way?
   - [agent] A good point, and she can: two bookings of one hour each. The answer to the question itself: a place in the list, because neither court is free for both hours.

## 2026-12-30 — Task 5-1b: `POST /clubs/{id}/waiting-list`

1. It is 18:30, all courts are taken. Anna wants a place in the list for 19:00 today. What does she get and why? (where to look: `internal/availability/booking.go:72-80`)
   - [owner] 400: we decided not to give a place when less than an hour is left.
   - [agent] Right. The reason for exactly an hour: later a paid booking cannot be cancelled, so a court hardly becomes free.
2. Anna pressed the button "join the list" twice, and there is no `Idempotency-Key`. How many places, and what protects her? (where to look: `migrations/000012_create_waiting_list.up.sql:16-18`)
   - [owner] One, protected by the `UNIQUE` in the database.
   - [agent] Right. This closes question 1 of 5-1a.
3. Boris held the only court for 19:00 tomorrow 20 minutes ago and has not paid, the database still says `held`. Anna asks for a place. Which code, and which field of the booking tells us? (where to look: `internal/store/waiting.go:57-58`, `internal/httpapi/waiting.go:90`)
   - [owner] 409, the court is free; the status of the booking tells us.
   - [agent] The code is right, the field is not, the second time (5-1a, question 2): the status says `held`, that is "taken". `held_until` tells us: it is in the past. For later review.

## 2026-12-30 — Task 5-2a: outbox

0. [owner] asked about `outbox_to_send_idx`: is it a unique index, for the worker to find unsent events faster?
   - [agent] For the worker, yes. Not unique but partial: `WHERE sent_at IS NULL` keeps only the unsent rows in it.
1. Boris cancels, the status is changed, and the service crashes before `Commit`. What is in the database? (where to look: `internal/store/bookings.go:639-656`)
   - [owner] The status is rolled back, and there is no row in `outbox`.
   - [agent] Right.
2. Anna presses "cancel", and her payment comes at the same moment. Why `FOR UPDATE`, what would happen to her money without it? (where to look: `internal/store/bookings.go:617-624`, `TestCancelWaitsForPayment`)
   - [owner] It locks the row? Did not quite understand what it gives and what "the payment comes" means, a refund? Without it she probably would not see the refund.
   - [agent] It locks the row, right, and the guess about the refund is right too. "The payment comes" is the webhook of Stripe: Anna has paid. Without the lock we read `held` (not paid), the webhook writes `confirmed`, and we cancel by the old answer, without a refund. The question used a term without explaining it. For later review.
3. The hold of Boris ended at 12:15, the worker expired it at 12:15:08, then Boris pressed "cancel". How many times is the court in `outbox`, and which line decides? (where to look: `internal/store/bookings.go:648`)
   - [owner] Not once: there is a check for the status `expired`, and the booking has it.
   - [agent] The line is right, and the cancel indeed adds nothing. But the court is there once: the worker wrote it at 12:15:08.

## 2026-12-30 — Task 5-2b: the worker sends freed courts to SQS

1. The message is sent to SQS, and the service crashes before `sent_at` is written. What does the worker do after the restart, how many times is the message in the queue? (where to look: `internal/worker/worker.go:127-131`)
   - [owner] Twice, it is not critical for us.
   - [agent] Right. It stays not critical only if 5-3 takes a repeat into account.
2. Three rows in `outbox`. The first is sent, SQS answers the second with an error. What happens to the third on this pass, is it lost? (where to look: `internal/worker/worker.go:135`, `internal/worker/worker_test.go:266`)
   - [owner] It is not sent, there is a `break`.
   - [agent] Right. And it is not lost: `sent_at` is empty, the next pass takes the second and the third.
3. SQS is down for an hour. Boris cancels a booking. Does he get an error, what happens to the message? (where to look: `internal/store/outbox.go`, `addFreedCourts` and `OutboxToSend`)
   - [owner] The worker will try to send the message until it succeeds, the status will not change.
   - [agent] Right about the message: `sent_at` stays empty until it is sent. Not said: Boris gets no error, 200, and his booking becomes `cancelled` at once. The cancel writes only to the database and does not know about SQS.

## 2026-12-30 — Task 5-3a: two workers

1. Stripe hangs for 5 seconds, and Boris cancels a booking. When does the message go to SQS, and why is Stripe not in the way? (where to look: `cmd/api/main.go:114-119`)
   - [owner] In 2 seconds, because another worker is responsible for it, not the Stripe one.
   - [agent] Right: within 2 seconds, each worker has its own goroutine.
2. The service is being stopped while the Stripe worker returns money to Anna. What does `workers.Wait()` do, what could happen without it? (where to look: `cmd/api/main.go:101`)
   - [owner] We wait until the work is finished, otherwise there would be no mark of the refund in the database.
   - [agent] Right. And even then Anna would not be paid twice: after the start the worker asks again, and Stripe recognises the idempotency key.
3. The service is started without a Stripe key. How many workers run, do overdue holds expire? (where to look: `cmd/api/main.go:93-97`, `internal/worker/courts.go:37`)
   - [owner] One, the holds work, they are in the other worker.
   - [agent] Right.

## 2026-12-30 — Task 5-3b: hold a freed court for the first in the list

1. One court, free 19:00-20:00. Anna, the first, waits for 19:00-21:00, Boris, the second, for 19:00-20:00. Who gets the court, what about the other one? (where to look: `internal/store/give.go:95-101`, `internal/store/give_test.go:63`)
   - [owner] Boris gets it, Anna waits further.
   - [agent] Right.
2. SQS delivers the same message twice. By the first one Anna got the court. What happens on the second, and why? (where to look: `internal/store/give.go:110`, `internal/store/give_test.go:128`)
   - [owner] Nothing, the guarantee is at least once.
   - [agent] Right that nothing happens. But "at least once" is why the second message comes, not why it is harmless. Harmless because Anna left the list in the same transaction in which she got the court.
3. A booking locks the court first, then the club. What can happen if `GiveFreedCourts` locks the club first, then the courts? (where to look: `internal/store/give.go:57-66`)
   - [owner] Somebody books the court and it cannot be taken. Did not understand how the logic differs from an ordinary booking.
   - [agent] No: a deadlock. The booking has the court and waits for the club, we have the club and wait for the court. The logic does not differ, and the order must not either. That a booking locks the club at all is not visible in its code: the foreign key does it on `INSERT`. For later review.

## 2026-12-30 — Task 5-3c: the first in the list gets the court

1. The worker held a court for Anna and crashed before the message was deleted. What happens in 30 seconds, does Anna get a second court? (where to look: `internal/worker/courts.go:90-93`, `internal/store/give.go:110`)
   - [owner] She does not, the message is simply deleted.
   - [agent] Right: it comes again, Anna is not in the list any more, there is nothing to do, and it is deleted.
2. What goes wrong if the message is deleted first and the court is given after that? (where to look: `internal/worker/courts.go:90-93`)
   - [owner] We lose the court.
   - [agent] Right: a crash in between, and the court is free, but nobody in the list will hear about it.
3. Anna got the court and has not paid in 15 minutes. How does Boris, the second in the list, get it? The steps in your own words. (where to look: `internal/worker/courts.go:42-57`, `addFreedCourts` in `internal/store/outbox.go`)
   - [owner] Anna leaves the queue, the worker takes Boris, sees that there is a free court and sends him a message.
   - [agent] The end is right. Two corrections: Anna left the list at once, when she got the hold, not after 15 minutes. And the middle is missing: the worker expires her hold and writes to the outbox → SQS → the worker reads the message → walks the list → a hold for Boris and a line in the log. For later review.

## 2026-12-30 — Task 6-1: metrics of requests

1. Anna cancels booking 15, Boris booking 16, both get 200. How many series are there and what is in `_count`? What if `route` were the real path? (where to look: `internal/httpapi/metrics.go:16` and `:29`, `internal/httpapi/metrics_test.go:46`)
   - [owner] 2 in the count; with the real path there would be two lines with 1 in each.
   - [agent] Right.
2. The buckets of `GET /clubs`: `le="0.005"` 60, `le="0.01"` 90, `le="0.025"` 100, `_count` 100. How many requests took from 5 to 10 ms, how many longer than 10 ms? (where to look: `curl -s localhost:9091/metrics`)
   - [owner] Did not know the unit of `le`. [agent] Not explained before: seconds.
   - [owner] From 5 to 10 ms they get into two fields, so 150; longer: 100.
   - [agent] No: 30 and 10. A bucket includes all the smaller ones, so they are subtracted, not added: 90 - 60 and 100 - 90. For later review.
3. The server of metrics on 9091 breaks while the service works. Can Anna book a court? How do we learn about it? (where to look: `cmd/api/metrics.go:37-41`)
   - [owner] Everything works, only the metrics are not available.
   - [agent] Right. Not said: a line `metrics: server stopped` in the log, level ERROR.

Questions of the owner: does `newRegistry` have to return a pointer (it does, `NewRegistry` of the library gives one already); is `le="+Inf"` normal (yes, all requests, also those longer than 10 seconds).

## 2026-12-30 — Task 6-2: Prometheus and Grafana

1. The service is restarted, its counters start from zero. Are the requests of the last hour still on the graph, and why? (where to look: `compose.yaml:100`)
   - [owner] Yes, the data is kept in a volume.
   - [agent] Right: in the volume of Prometheus, which had already taken the numbers.
2. In a minute `_count` grew from 1200 to 1500. How many requests per second does the graph show, why not draw 1500 itself? (where to look: `deploy/grafana/dashboards/http.json:94`)
   - [owner] Did not understand the question. [agent] Asked again in smaller steps, and what happens at night without requests.
   - [owner] 300 came, 50 per second. Then corrected this without a hint: 5.
   - [agent] Right, 300 / 60 = 5. Not answered: at night `_count` stays at 1500 and the graph falls to 0, which is why the speed is drawn and not the number. For later review.
3. Buckets: `le="0.1"` 80, `le="0.25"` 96, `le="0.5"` 100. How many took from 100 to 250 ms? Between which two numbers is the time in which 95 of 100 are answered? (where to look: `deploy/grafana/dashboards/http.json:165`)
   - [owner] 4 or 16, depending on what the parameters mean, forgot again.
   - [agent] 16; 4 is the next interval, 250-500 ms. The neighbours are subtracted now, unlike in 6-1. `le` is the upper limit in seconds. Explained: the 95% is between 100 and 250 ms, 80 are too few and 96 are enough.

## 2026-12-30 — Task 6-3a: attempts to book by result

1. Boris opens `GET /bookings`, the request goes through `countedStorage`. Does `booking_attempts_total` change, and why? (where to look: `internal/httpapi/metrics.go:60-71`)
   - [owner] No, we do not watch the viewing of bookings here.
   - [agent] Right: only `CreateBooking` is written anew, the other methods go straight to the database.
2. `taken` has grown sharply, the rest is as usual. Is the service broken? And if it is `no_price`? (where to look: `internal/httpapi/metrics.go:77-80`)
   - [owner] The courts are taken; `no_price` is our problem with the prices, they have to be set.
   - [agent] Right.
3. "How many messages wait to be sent now" and "how many bookings were created since the start": which one is a counter, which one a gauge? (where to look: the brief of 6-3)
   - [owner] Created is a counter, waiting is a gauge.
   - [agent] Right: the first only grows, the second goes up and down.

## 2026-12-30 — Task 6-3b: see when a worker has stopped

1. SQS hangs for a minute, the database and Stripe work. What do the lines `courts` and `stripe` show, and why differently? (where to look: `cmd/api/main.go:102-107`)
   - [owner] Stripe works as usual; did not understand what `courts` measures.
   - [agent] Right about Stripe. The meaning of the line had been explained badly: seconds since the last pass in which every step went well. The courts need SQS for two of their steps, so their line grows.
2. The worker of the courts hangs and writes nothing. Why does its line grow all the same? (where to look: `internal/worker/health.go:28-31`, `deploy/grafana/dashboards/bookings.json:79`)
   - [owner] It counts how long it has not worked, so the line grows.
   - [agent] Nearly: the line grows, but the graph counts, not the worker: the time now minus the last time written.
3. Stripe refuses again and again to return 40 GEL to Anna, the other refunds go through. What happens to the line `stripe`, is it right? (where to look: `internal/worker/stripe.go:97-118`)
   - [owner] Not sure about the line; Stripe will be asked until it is done.
   - [agent] Right about the tries. The line grows: no pass is fully good. And it should: Anna waits for her money.
4. Asked after the explanation: the database is stopped for 30 seconds, then started. What do both lines do?
   - [owner] They grow, then go down.
   - [agent] Right. Not slowly: one good pass, and the line is at a few seconds at once.

## 2026-12-30 — Task 6-3c: messages that wait

1. SQS does not answer for 10 minutes, 3 bookings of one court each are cancelled. What does the line `outbox` show, and what when SQS is back? (where to look: the checks of issue #108 in the journal)
   - [owner] 3, and it goes down when the queue works again.
   - [agent] Right.
2. `outbox` is 0, `queue` has been 1 for an hour. Does sending work, where to look for the reason? (where to look: `internal/worker/courts.go:93-123`)
   - [owner] A broken message hangs in the queue.
   - [agent] Right. Not said: sending works, `outbox` is empty; which message it is, the log says every 30 seconds.
3. The database is stopped, the worker cannot count the rows of `outbox`. The line was at 2. What does it show now, and which other graph says that the number cannot be trusted? (where to look: `internal/worker/backlog.go:42-47`)
   - [owner] 0; the previous graph shows how long the database has been down.
   - [agent] The graph is right: the line of the courts grows. But the number is 2, the old one: after an error `Set` is not called. A 0 would be worse, it looks as if all is well. For later review.

## 2026-12-30 — Task 6-4: the trace of a request

1. Anna's booking took a second. In its trace `SELECT id FROM courts ... FOR NO KEY UPDATE` took 980 ms, the other steps 1-2 ms. Is the database slow? What happened in these 980 ms? (where to look: the trace in the journal, issue #110)
   - [owner] The booking waited for another lock.
   - [agent] Right: somebody else held the row of the court. The database is not slow, the other queries took 1-2 ms.
2. The answer time has grown for everybody. Metrics or a trace first, and what does the second one tell? (where to look: the brief of 6-4)
   - [owner] The metrics.
   - [agent] Right: they show which route and since when. Not said: then a trace of one slow request shows which step takes the time.
3. A new method of the store gets `context.Background()` instead of the `ctx` of the request. Is the query made, is it in the trace, and why? (where to look: the comment of `openPool` in `cmd/api/main.go`)
   - [owner] It is made, but without a trace.
   - [agent] Right. Why: the number of the trace is in `ctx`, and an empty one has none. The deadline of the request is lost too.

## 2026-12-30 — Task 6-5: the trace through outbox and SQS

1. Boris gets his answer in 5 ms, the worker sends the message 1.5 seconds later. Why can it not take the `ctx` of his request, where does it get the number of the trace? (where to look: `internal/store/outbox.go:12-24`, `internal/worker/courts.go:82`)
   - [owner] It has no such context, so it takes the id from `traceparent`.
   - [agent] Right: the column of `outbox`. The `ctx` of the request was gone with the answer.
2. The number in the row of `outbox` is broken: `nonsense`. Does Anna get the court, what happens to the trace? (where to look: `internal/tracectx/tracectx.go:20-24`, `TestTraceBeginsInWorker`)
   - [owner] The context comes back as it is; the court is not affected, the trace may be broken.
   - [agent] Right. More exactly: the trace of Boris ends at `outbox`, and a new one begins with the sending.
3. The whole way in the trace, from the cancel of Boris to the court for Anna, and why is there a pause of more than a second? (where to look: the trace in the journal, issue #112)
   - [owner] The request of Boris, the row in the outbox with the trace in it, then the worker takes the task, finds the right trace and writes all the other steps there.
   - [agent] Right, better than in 5-3c. Not said: SQS is in the middle, the worker first sends the message there, then reads it and walks the waiting list. The pause: the worker makes a pass every 2 seconds.
