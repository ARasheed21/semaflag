# Go notes 6: admin tokens and their command

An admin token will be needed to change flags. This part only makes and revokes
tokens. Signing in with one comes in the next part.

Read it in this order:

1. [`00004_admin_tokens.sql`](../../internal/store/migrations/00004_admin_tokens.sql):
   the table, and the one right that the service gets.
2. [`admin_tokens.go`](../../internal/store/admin_tokens.go): create and revoke.
3. [`main.go`](../../cmd/semaflag/main.go): `run`, then `changeToken`.
4. [`admin_tokens_test.go`](../../internal/store/admin_tokens_test.go): the last
   test tries to break in with the service's own login.

## New ideas, compared with what you know

| Go | Closest thing you know | The difference that matters |
| --- | --- | --- |
| `out io.Writer` | A file object in Python, `OutputStream` in Java | Anything with a `Write` method fits, without declaring it. The program passes `os.Stdout`, a test passes a `strings.Builder` |
| `io.Discard` | `/dev/null` | A writer for output that nobody needs |
| `fmt.Fprintln(out, ...)` returns an error | `print(..., file=out)` raises | Writing can fail. Here that matters, because the token is shown only once |
| `KeyHash(hash)` | `bytes` to a fixed-size type | Turns a slice into an array, and panics if it is too short. The table's length check makes that impossible |

## Decisions worth questioning

- **The service cannot make tokens.** If a request ever tricked it into running
  SQL, the database would still refuse. The cost: you need the owner's login on
  your computer to make one.
- **The name is the primary key.** One name is one token forever, and the database
  itself guarantees it. The cost: replacing a token needs a new name.
- **Errors never repeat the name you typed.** You may paste the token there by
  mistake, and errors are logged.

## Try it

1. In the migration, change `GRANT SELECT` to `GRANT SELECT, INSERT` and run
   `go test ./internal/store`. Which test notices?
2. In `admin_tokens.sql`, remove `AND revoked_at IS NULL`, generate the code again
   and run the tests. What would revoking twice do to the saved date?
