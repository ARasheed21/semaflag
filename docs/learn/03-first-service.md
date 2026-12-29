# Go notes 3: the first real service

This version has no flags. It proves that every part connects: the program, the
database, the checks and the host. Problems between parts are cheapest to find
while there is almost no code.

Read it in this order:

1. [`cmd/semaflag/main.go`](../../cmd/semaflag/main.go): `run` picks a command,
   and `serve` is the whole start-up on one screen.
2. [`internal/store/store.go`](../../internal/store/store.go): `Migrate`, then
   `Open`.
3. [`migrations/00001_projects.sql`](../../internal/store/migrations/00001_projects.sql)
   and [`queries/environments.sql`](../../internal/store/queries/environments.sql).
   The Go files next to the second one are generated, so skip them.
4. [`internal/server/server.go`](../../internal/server/server.go): you know this
   from the hosting test.

## New ideas, compared with what you know

| Go | Closest thing you know | The difference that matters |
| --- | --- | --- |
| `cmd/` and `internal/` | An entry point and private packages | A habit for `cmd`, but the compiler enforces `internal` |
| `goose` | Alembic or Flyway | Plain SQL files with `Up` and `Down` parts |
| `sqlc` | The opposite of SQLAlchemy | You write the SQL and it writes the Go. A wrong column name fails in CI, not in production |
| `pgxpool` | SQLAlchemy's engine | Keeps a few open connections and lends them out |
| `//go:embed` | Package data files | Puts the SQL files inside the program |
| `fmt.Errorf("...: %w", err)` | `raise X from err` | Adds what we were doing and keeps the original error |
| `func(string) string` as a parameter | Passing a function in Python | `run` receives `os.Getenv`, so a test can supply its own settings |

## Decisions worth questioning

- **Two commands instead of updating tables on start.** A failed update stops the
  deployment while the old version keeps running. Later, `serve` can also use a
  database user that is not allowed to change the history.
- **Read first, listen second.** The service accepts requests only when it has its
  data. The cost is that it cannot start while the database is down.
- **`/healthz` never asks the database.** Railway calls it all day, which would
  keep the free database awake. The cost is that it does not notice a database
  that fails later, and that is intended: rules are served from memory.

## Try it

PowerShell, with your local PostgreSQL. Create an empty database named
`semaflag` first, and put your own password in the address.

```powershell
$env:DATABASE_URL = "postgres://postgres:PASSWORD@localhost:5433/semaflag?sslmode=disable"
go run ./cmd/semaflag migrate
go run ./cmd/semaflag serve
```

1. Open <http://localhost:8080/healthz>, then stop PostgreSQL and open it again.
   Why does it still work?
2. Press Ctrl+C and start it again while PostgreSQL is stopped. Why does it fail
   now?
3. Misspell a column in `environments.sql` and run the `sqlc` command from
   `CLAUDE.md`.
