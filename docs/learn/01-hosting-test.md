# Go notes 1: the hosting test

Read [`spike/hosting/main.go`](https://github.com/ARasheed21/semaflag/blob/01115dc461a2f3ff3c42ad725edd51a97e4d7610/spike/hosting/main.go)
from the top. This small web service has done its job and is deleted, so the link
shows an older version. The real service is built on the same ideas.

## One request, step by step

1. `main` calls `run`, which prepares the rules and starts the server.
2. A request to `GET /v1/ruleset` arrives. Go runs each connection in its own
   **goroutine**, a very cheap thread.
3. The handler compares the caller's `If-None-Match` with the current ETag.
4. If they match, it answers `304` with no body. Otherwise it sends the rules.

## New ideas, compared with what you know

| Go | Closest thing you know | The difference that matters |
| --- | --- | --- |
| `if err != nil` | `try` and `except` | Errors are ordinary return values. You see every place that can fail, at the cost of more lines |
| `context.Context` | A cancellation token | Passed along by hand. Here it carries "the host wants us to stop" |
| `go func() {...}()` | `asyncio.create_task` | No `async` or `await`. Any function can run at the same time as others |
| `chan error` | `asyncio.Queue` | How goroutines hand results to each other. `select` waits for whichever comes first |
| `defer` | `finally` | Runs when the function ends, written next to the thing it cleans up |
| `http.NewServeMux` | FastAPI's router | Part of the language's library. It does not validate input for you |

## Why it is written this way

- **Time limits on the server.** Go sets none by default, so a slow or hostile
  client could hold a connection open forever.
- **`main` only calls `run`.** `os.Exit` skips every `defer`, so the real work
  happens in a function that can return an error and clean up first.
- **A table of cases in the test.** One loop and many cases is the usual Go style.
  The flag rules will be tested the same way.

## Try it

Get the old version with `git checkout 01115dc`, and return with
`git checkout main`.

1. Run `go run .` in `spike/hosting`, then open <http://localhost:8080/v1/ruleset>.
2. Change `GET /healthz` to answer `200` with the text `ok`. Add a test for it.
3. Remove the `If-None-Match` check and run `go test ./...`. Read what fails.
