# Semaflag

Read `docs/prd.md` and `docs/design.md` before changing behaviour. If the code
has to differ from them, update them in the same pull request.

## Commands

- Test: `go test -race ./...` (without a C compiler: `go test ./...`)
- One test: `go test -run TestName ./...`
- Format and vet: `gofmt -l .` and `go vet ./...`
- After changing SQL: `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0 generate`

Database tests are skipped unless `TEST_DATABASE_URL` names a PostgreSQL server
where new databases can be created.

## Rules

- The owner merges. Never merge, deploy or force-push without their word.
- One idea per pull request. The description says what to read first and why.
- The owner is learning Go and knows Python, FastAPI, Java and Flutter. Explain
  each new Go idea when it first appears, and add longer notes to `docs/learn/`.
- Comments say why, not what.
- A new dependency or a change to a decision needs options and tradeoffs first,
  then a record in `docs/adr/`.
- This repository is public: no secrets, real IDs or user data, tests included.
- Logs never contain keys, tokens, targeting IDs or attributes.

## Gotchas

- The owner's computer runs Windows without Docker. Everything must also run
  without it. Local PostgreSQL 17 listens on port 5433.
- SDK requests must never reach the database, or it can never sleep and the free
  hours run out.
- Go and Python must decide identically. Change the shared cases first.
