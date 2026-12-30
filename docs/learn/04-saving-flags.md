# Go notes 4: saving a flag and its history

A change to a flag is saved together with a record of who made it. If either one
fails, neither is saved.

Read it in this order:

1. [`migrations/00002_flags.sql`](../../internal/store/migrations/00002_flags.sql):
   the three new tables, and the role that cannot change the history.
2. [`flags.go`](../../internal/store/flags.go): start at `changeFlag`, then see how
   `UpdateFlag` and `StopFlag` use it.
3. [`validate.go`](../../internal/store/validate.go): what is refused, and why.
4. [`flags_test.go`](../../internal/store/flags_test.go): each test names the PRD
   requirement that it proves.

## One change, step by step

1. Begin a transaction and lock the flag's row. Anyone else changing the same flag
   in the same environment waits here.
2. Compare the version that the person was looking at with the saved one. If they
   differ, someone else saved first: refuse with `ErrConflict`.
3. Save the new state with the version increased by one.
4. Add the history record with the state before and after.
5. Commit. Until this moment nobody else sees any of it.

Stopping a flag skips step 2.

## New ideas, compared with what you know

| Go | Closest thing you know | The difference that matters |
| --- | --- | --- |
| `func(q *queries.Queries) error { ... }` as an argument | A lambda, or `with session.begin():` | `change` opens the transaction, runs your function, and commits only if it returns no error |
| `var ErrConflict = errors.New(...)` and `errors.Is` | An exception class and `except` | An error is a value that you compare. `errors.Is` also finds it inside a wrapped error |
| `errors.As(err, &refused)` | `except PgError as refused` | Finds an error of a certain type and lets you read its fields |
| `Settings` inside `Flag` without a name | Inheritance, a little | Embedding: `flag.Rules` works, but `Flag` is not a kind of `Settings` |
| `json.RawMessage` | Keeping the original JSON text | Large numbers inside a flag's value are not rounded |
| `wait.Go(func() {...})` | `asyncio.gather` | Starts goroutines and waits for all of them. The test uses it to save at the same moment |

## Decisions worth questioning

- **A lock and a version.** The lock makes simultaneous saves take turns. The
  version notices that you edited an old copy, perhaps minutes ago. Neither one
  does the other's job.
- **Stopping never conflicts.** In an emergency, off is right whatever someone else
  just saved.
- **The database protects the history, not only our code.** The service's login has
  no right to change or delete records. The cost is a second login to look after.
- **Names in the history are copied, not linked.** A record still makes sense if a
  flag is renamed or removed one day.
- **An `@` in a rule or a variant name is refused.** The history is kept forever, so
  an email address could never be removed from it. The reason never repeats the
  refused text, because reasons may reach a log. The cost is that a harmless `@` is
  refused too. The content a variant returns is not checked, because a support
  address there can be right.

## Try it

Database tests need a server where they may create databases:

```powershell
$env:TEST_DATABASE_URL = "postgres://postgres:PASSWORD@localhost:5433/postgres?sslmode=disable"
go test ./internal/store
```

1. In `UpdateFlag`, delete the version check and run the tests. What breaks?
2. In `flags.sql`, remove `FOR UPDATE OF flag_configs`, generate the code again
   and run them. Why does the version check alone not catch this?
