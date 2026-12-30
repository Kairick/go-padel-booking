# go-padel-booking

Learning project: a padel court booking service in Go (PostgreSQL, Kubernetes, AWS).
Spec (source of truth for stages and scope): ~/docs/pet/wiki/career/wiki/learning/padel-booking-go.md
The owner (Anatoly) knows Python well and is new to Go, K8s and AWS. The goal is competence,
not just working code: every task must leave the owner able to explain it.

## Roles

- **[agent]** — expert and teacher. Explains concepts, proposes options, writes code,
  tests and infra, reports bugs and anomalies **immediately** (never hidden for the sake of an exercise).
- **[owner]** — learner and decision-maker. Chooses among options, sets product criteria,
  reviews diffs, answers quizzes, merges. Not expected to know the subject in advance.

## Task cycle (applies to everything: Go, SQL, Terraform, K8s manifests, AWS setup)

1. **Small task, one concept** — a handler, a booking transaction, a VPC module, an IAM role.
   Diff ≤ ~100–150 lines. If it grows, split it.
2. **Brief, before any code** [agent]: explain the concept in 3–5 sentences, compared with
   Python where possible (goroutine ↔ asyncio, `error` ↔ exceptions, interfaces ↔ protocols).
   Give 2–3 options with pros and cons.
   [owner] picks one and writes one sentence "why". No choice, no code.
3. **Code** [agent] writes the code. [owner] reads the diff and marks unclear lines;
   [agent] explains them.
4. **Quiz** [agent] asks 2–3 questions ("what happens if…", "why this way", "predict the output").
   [owner] answers; [agent] then checks the answers and explains the mistakes. Then [owner] asks questions back.
5. **Hands-on, optional** [owner]: change the behaviour, find a planted bug, or write a test.
6. **AWS / K8s**: same cycle. [agent] explains what is configured and why; [owner] checks the
   result directly (AWS console, `kubectl`, `aws` CLI) and answers the quiz.

## Journal and authorship

- `docs/journal.md` — one entry per task: date, issue, decision, why. Every idea, finding,
  decision and line of code is marked `[owner]`, `[agent]` or `[agent → owner]`
  (agent proposed, owner accepted or changed it). No mark = agent.
- `docs/quiz.md` — quiz questions and the owner's answers, per task, kept for later spaced review.
- Authorship is agent-first: the agent writes the code. The owner's part is choices, criteria,
  review, quiz answers and whatever was done by hand. Mark honestly — this journal is used
  later to describe the work in interviews.

## Pipeline

issue → branch → PR → CI → review → quiz → merge by owner

1. Task is created as a GitHub Issue (scope, acceptance check, chosen option from the brief).
2. [agent] works in a branch `<issue-number>-<slug>`, never on `main`.
3. [agent] opens a PR that references the issue (`Closes #N`), with a short "what and why".
4. CI (GitHub Actions): build, `go vet`, `golangci-lint`, tests. Must be green.
5. Review: Codex review of the PR; [agent] fixes real findings, [owner] reads the diff.
6. Quiz (step 4 of the cycle) happens before merge; answers go to `docs/quiz.md`.
7. **Only the owner merges.** The agent never merges, never pushes to `main`,
   never force-pushes shared branches.

Done by hand first; automate a step only when the manual version starts to hurt.

## Rules for the agent

- Before saying "done": run the real scenario (curl the endpoint, apply the manifest, run
  `terraform plan`), not just "tests are green". Invariants (e.g. no double booking) get a
  property-based test.
- A failing check: at most three fix attempts, then stop and report what fails, what was tried,
  and the hypothesis.
- Never weaken tests, lint rules or acceptance criteria to make them pass — only with the owner's consent.
- AWS: real AWS only in short sessions with `terraform destroy` and a check that nothing is left.
  Default to the local AWS emulator. Watch for NAT Gateway, forgotten RDS, EKS. Budget alert is $10.
- No secrets in the repo (public on GitHub).

## Commands

Local (Makefile):
- `make build` — binary `bin/api` from `./cmd/api` (CI runs `go build ./...`: compiles all packages, keeps no binary)
- `make vet` — `go vet ./...`
- `make test` — `go test -race ./...`; needs Docker running: `internal/store` tests start their own PostgreSQL
  (testcontainers-go) and apply `migrations/` with golang-migrate as a library
- `make lint` — `golangci-lint run`
- `make run` — server on `:8080` with the local `DATABASE_URL`; check `curl -i localhost:8080/health` (process alive)
  and `/ready` (DB answers: 200, else 503)
- `make up` — `docker compose up --build -d`: `api` (image from `Dockerfile`) + `db` (PostgreSQL 19,
  user/password/db `padel`, local only), both bound to `127.0.0.1` (8080 and 9091 for metrics, 5432), and `aws-emulator` (SQS, in memory) + `queue`
  (creates the queue `freed-courts` and exits). `api` lives in the network of the emulator: restarted the emulator → run `make up` again.
  Also `prometheus` (http://localhost:9090) and `grafana` (http://localhost:3000, dashboards `Padel: ...`; to edit: admin/admin, then export the JSON
  into `deploy/grafana/dashboards/`).
  Look into the queue: `docker compose run --rm queue sqs receive-message --queue-url https://localhost:9297/000000000000/freed-courts`. Logs: `docker compose logs api`;
  psql: `docker compose exec db psql -U padel -d padel`
- `make down` — `docker compose down`; DB data stays in the `db-data` volume (`docker compose down -v` deletes it)
- `make migrate` — apply new migrations from `migrations/` (golang-migrate image, compose service `migrate`,
  profile `tools`, so `make up` does not start it; starts `db` if needed). `make migrate-down` — roll back one.
  Other commands: `docker compose run --rm migrate version` / `force N` (after a failed, "dirty" migration)

CI (`.github/workflows/ci.yml`) writes the same commands directly, by owner's choice (journal 0c-3):
keep the two in sync when changing either. CI also builds the Docker image (`docker` job).

Env vars (`internal/config`): `PORT` (8080), `METRICS_PORT` (9091, `GET /metrics` for Prometheus, not for the internet), `LOG_LEVEL` (info: debug/info/warn/error),
`LOG_FORMAT` (text: text/json), `DATABASE_URL` (required, no default; holds a password, never log it),
`STRIPE_SECRET_KEY` (optional, a secret, never log it; only `sk_test_`/`rk_test_`; without it payments answer 503). For `make up` it is
read from `.env` in the root of the repo (gitignored), and so is `STRIPE_WEBHOOK_SECRET` (optional, a secret, `whsec_...`; without it paid
bookings are not confirmed). Locally Stripe reaches us only through the CLI (`brew install stripe-cli`):
`stripe listen --forward-to localhost:8080/stripe/webhook`, its secret: `stripe listen --print-secret`.
`OTEL_EXPORTER_OTLP_ENDPOINT` (optional, `http://...`; without it no traces; set in compose).
`SQS_QUEUE_URL` (optional, `https://...`; without it messages about freed courts wait in `outbox`; set in compose; the AWS library also reads `AWS_*`).
Invalid or missing value → error and exit code 1.
Stop (Ctrl+C, SIGTERM): requests in flight get up to 8 seconds (`stopTimeout`), exit code 0, or 1 if some were cut off; a second
signal kills at once (journal 2026-12-25, 4-2b). In fish: `env PORT=9090 make run`.
DB down at start is not fatal: the service starts, `/ready` is 503 until the DB answers (journal 1-2).

## Stack

Decided at briefs; record each decision here with a link to its journal entry.
- Go 1.27.5 (brew); golangci-lint 2.16.0 (brew)
- Docker image: multi-stage, `golang:1.27.5-alpine` → `distroless/static-debian13:nonroot` (~18 MB, no shell);
  local PostgreSQL 19 via compose, password in `compose.yaml` (local only). See journal 0c-6.
- Local Kubernetes: kind 0.33.0 (node k8s 1.37.0); kubectl 1.37.4 from brew
  (`/usr/local/bin/kubectl` symlink replaced — OrbStack updates may restore its own 1.33)
- PostgreSQL driver: `pgx` v5, one `pgxpool.Pool` per process (journal 2026-12-16, 1-2)
- Property-based tests: `pgregory.net/rapid` (journal 2026-12-16, 1-1)
- Migrations: golang-migrate v4.20.1 as the `migrate/migrate` image in compose; plain SQL, up + down file,
  explicit `BEGIN`/`COMMIT` (journal 2026-12-17, 1-3)
- No double booking: exclusion constraint `booking_courts_no_overlap` in the DB (`btree_gist`), error `23P01`
  (journal 2026-12-24, 2-1); `CreateBooking` locks the court rows first, only against deadlocks (2-3);
  several courts always in ascending id order, any new code that locks courts must do the same (3-1)
- Who books: `bookings.user_id` → `users`; for now the `X-User-ID` header taken on trust (read in 2-5b), Bearer token
  later, before stage 8 (issue #42; journal 2026-12-25, 2-5 brief)
- Hold: a new booking is `held` for 15 minutes (`availability.HoldFor`); overdue holds are removed by `CreateBooking` itself
  (`expireHolds`), readers must check `held_until` too, the status alone may be out of date (journal 2026-12-25, 4-1)
- Background workers: `internal/worker`, two goroutines inside the service, owner's idea (journal 2026-12-30, 5-3a): `Courts` every 2 seconds (expires
  the other overdue holds, sends freed courts to SQS, reads them back and gives them to the waiting list; the notification is a line `notify:` in the log) and `Stripe` every 10 (closes pages, refunds); separate programs by stage 7
- Money: whole units of the currency (40 = 40 GEL), integers, owner's decision; one price per club (`clubs.price_per_hour`,
  `currency`), the sum is fixed in `bookings.amount`. Stripe takes minor units: convert only at its boundary (journal 2026-12-25, 4-3).
  A club without a price takes no bookings; locally:
  `docker compose exec db psql -U padel -d padel -c "UPDATE clubs SET price_per_hour = 40, currency = 'GEL'"`
- Payment: Stripe Checkout through `stripe-go` v87, package `internal/payment`; `POST /bookings/{id}/payment` gives the link, the booking
  does not wait for Stripe. Never call Stripe inside a transaction; always with a deadline and an idempotency key. The page is
  stored in `bookings` (`payment_page_id`, `payment_page_url`), no table of payments, owner's decision;
  the worker closes the pages of expired and cancelled bookings (`payment_page_closed_at`) (journal 2026-12-28, 4-4)
- That a booking is paid we learn only from Stripe: `POST /stripe/webhook`, signed; `held` → `confirmed` in the request itself, a repeated event
  is recognised by the status, no table of events, owner's decision (journal 2026-12-28, 4-5)
- Paid too late: an `expired` booking gets its courts back if they are free and the game has not started (`ConfirmBooking`, called by the
  webhook and by the worker), otherwise a refund: `ConfirmBooking` sets `bookings.refund_needed_at`, final, the worker refunds and sets `refunded_at`; no table of refunds,
  owner's decision (journal 2026-12-29, 4-6)
- Cancelling: `POST /bookings/{id}/cancel`, a hold at any time, a confirmed booking up to 1 hour before the start (`availability.CancelBefore`), final (journal 2026-12-25, 2-7).
  A paid one is refunded whole: the same `UPDATE` writes the debt, the answer has `refund` (`pending`/`done`), `GET /bookings` does not, owner's decision (journal 2026-12-29, 4-7)
- Several courts: `court_ids` in `POST`, all or none, no limit on their number (3-1, 3-2b). A person always chooses the courts:
  no "any N free courts" mode, owner's decision (journal 2026-12-25, stage 3 closed)
- Waiting list: table `waiting_list`, one place = any one court of the club for 1–3 hours, the queue goes by `id`; refused while a court is free,
  owner's decision (journal 2026-12-30, 5-1a). `store.GiveFreedCourts` walks the list and holds courts; not paid in time → the place is lost, who has
  a booking for the whole time is removed, owner's decisions (5-3b). No dead-letter queue, owner's decision (5-3c). Order of locks everywhere: courts by id, then the club row
  `POST /clubs/{id}/waiting-list`: not later than `availability.CancelBefore` before the start, no number in the queue in the answer, owner's decision (5-1b)
- A court became free: a row in `outbox`, written by `addFreedCourts` in the same transaction; any new code that moves a booking out of `held`/`confirmed`
  must call it. No trigger, owner's decision (journal 2026-12-30, 5-2a). The worker sends the rows to SQS (`internal/queue`, `aws-sdk-go-v2`), first SQS, then
  `sent_at`; a message may come twice; sent rows are kept, the queue is created outside of the service, owner's decisions (5-2b)
- Decisions are made in Go, not by a `CASE` in an `UPDATE`: `SELECT ... FOR UPDATE`, `if`, `UPDATE`; for new code and queries that change anyway, owner's preference (5-2)
- Repeated `POST`: required `Idempotency-Key` header (UUID), stored in `bookings`, unique per user (journal 2026-12-25, 2-6)
- Queries: plain SQL through pgx, `Scan` by hand, package `internal/store` (journal 2026-12-17, 1-4)
- DB tests: testcontainers-go, one PostgreSQL container per test package (`TestMain`) (journal 2026-12-17, 1-4)
- Metrics: `prometheus/client_golang`, on a separate port, owner's decisions; labels only with few values, never a path or anything the client
  invents (`httpapi.MeasureRequests`, `httpapi.CountBookings`; journal 2026-12-30, 6-1, 6-3). Workers: the time of the last pass without errors
  (`worker.Watch`), owner's decision; a pass returns false if anything failed (6-3b); messages that wait
  are counted by the worker of the courts (`worker.CountBacklog`, 6-3c). Prometheus and Grafana start with `make up`, dashboards are files in `deploy/grafana`,
  owner's decisions (6-2)
- Traces: OpenTelemetry (`httpapi.TraceRequests`, `otelpgx`) → Tempo, looked at in Grafana (dashboard `Padel: traces`), owner's decisions; queries are recorded
  without values; pass the `ctx` of the request to every query, or it is not in the trace (journal 2026-12-30, 6-4). Through `outbox` and SQS
  the trace goes as a string, `internal/tracectx`; the worker goes on with the same trace, owner's decision (6-5)
- IaC: Terraform 1.17.3 (hashicorp tap)
- AWS: CLI 2.43.7; local AWS Emulator built from `deploy/aws-emulator/Dockerfile`, HTTPS :9297,
  in-memory. Load `deploy/aws-emulator/env.fish` only in a separate shell, never the main one.
- AWS account: new sign-up experience — AWS Builder ID owns the project account, **no root user**,
  MFA on the Builder ID (passkey + authenticator app). Free plan, $100 credits, until 2027-06-14.
  Never "Activate advanced features" (needs Paid, irreversible). CLI: named profile `padel` via
  `aws login --profile padel` (temporary keys of `AccountFullAccessRole`), region `eu-north-1`,
  no `default` profile on purpose. See journal 2026-12-14, stage 0b.
- Owner's shell is fish: shell snippets for the owner must be fish-compatible (test them).
