# Go basics course

Before stage 1. Owner's decision (2026-12-14): after the middleware tasks the code felt like magic, so the basics come first.

## How each lesson goes

1. [agent] A short explanation with a Python analogy.
2. [owner] Opens the exercise file `learn/NN_topic/…go` (a stub and a test) and writes 5–15 lines.
3. [owner] Runs `go test ./learn/NN_topic/` until the test is green.
4. [agent] Shows where this topic already appears in our code.
5. Two quiz questions, kept in `docs/quiz.md`.

## Lessons

| # | Topic | Python analogy | Where in our code |
|---|-------|----------------|-------------------|
| 1 | Variables, types, `:=` vs `=`, zero values | variables without annotations, but the type is fixed | `internal/config/config.go`: `cfg := Config{...}` |
| 2 | Functions, multiple return values, errors as values | `return x, err` instead of `raise` | `config.Load() (Config, error)` |
| 3 | Structs and methods | `@dataclass` and class methods | `Config`, `statusRecorder.Status()` |
| 4 | Pointers `*` and `&` | Python passes everything by reference; Go makes you say it | `newStatusRecorder` returns `*statusRecorder` |
| 5 | Interfaces and embedding | `Protocol` | `http.Handler`, `http.ResponseWriter` in `internal/httpapi/` |
| 6 | Functions as values, closures, `defer` | decorators and `try/finally` | `health(logger)`, `logRequests`, `recoverPanics` |

Finale: a walkthrough of one `curl localhost:8080/health` request through the code: `cmd/api/main.go` → `router.go` → `middleware.go` → `status_recorder.go` → response and log. Done when the owner can explain every line.

## Progress

- [x] 1. Variables and types
- [ ] 2. Functions and errors
- [ ] 3. Structs and methods
- [ ] 4. Pointers
- [ ] 5. Interfaces and embedding
- [ ] 6. Closures and `defer`
- [ ] Finale: walkthrough of `/health`
