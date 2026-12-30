# Go notes 5: SDK keys and rules in memory

An application sends its SDK key and receives every flag of one environment. The
answer comes from memory, so the free database can sleep while applications ask
every 10 seconds.

Read it in this order:

1. [`rules.go`](../../internal/rules/rules.go): start at `Memory`, then `Find`,
   `replace` and `Reload`. `PutFlag` and `RevokeKey` come last.
2. [`server.go`](../../internal/server/server.go): `sdkRules`, the new address.
3. [`sdk_keys.go`](../../internal/store/sdk_keys.go): how a key is made and revoked.
4. [`load.go`](../../internal/store/load.go): how everything is read at one moment.
5. [`sdk_rules_test.go`](../../internal/server/sdk_rules_test.go): closes the
   database first, then asks for the rules.

## One request, step by step

1. The application sends `GET /v1/sdk/rules` with `Authorization: Bearer <key>`,
   and `If-None-Match` with the ETag from its last answer.
2. We hash the key and look the hash up in memory. No match gives 401.
3. If the ETag is still the newest one, the answer is 304 with no body.
4. Otherwise the answer is 200 with all the rules and their new ETag.

An ETag is a fingerprint of the answer. Ours is the SHA-256 of the body, so the
same rules have the same ETag even after a restart.

## New ideas, compared with what you know

| Go | Closest thing you know | The difference that matters |
| --- | --- | --- |
| `atomic.Pointer[snapshot]` | Java's `AtomicReference` | Readers take the current snapshot without waiting. We never edit a snapshot, we replace it |
| `CompareAndSwap(old, made)` | `compareAndSet` on Java's `AtomicReference` | Replaces the snapshot only if it is still `old`. Nobody holds a lock, so nobody waits |
| A function as a parameter, `replace(func(old) ...)` | A lambda or callback | The function may run more than once, so it must not change anything outside itself |
| `[32]byte` as a map key | `bytes` as a `dict` key in Python | Fixed-size arrays can be compared and used as keys. Slices cannot |
| `var m Memory` is ready to use | A constructor | Go code tries to make the "zero value" useful, so no constructor is needed |
| Several `defer` lines | Nested `try/finally` | They run last to first. In `serve` that order stops the rereading before the database closes |
| `context.WithTimeout` | `asyncio.timeout` | The limit travels with `ctx` into the database call |
| `synctest.Test` | `freezegun` in Python, `fakeAsync` in Flutter | Time is pretend inside it, so a five-minute wait takes no time |

## A stop during a slow reload

A reload can take up to 30 seconds, and a stop must arrive within 15. So the stop
never waits:

1. The reload looks at the current snapshot, A, and starts reading the database.
2. You stop a flag. After it is saved, `PutFlag` builds snapshot B from A and swaps
   it in. The next request already sees B.
3. The reload finishes and asks to replace A. But A is no longer the current one,
   so the swap is refused and the reload starts again from B.
4. This time it reads the database after your stop, so the result includes it.

With a mutex, a lock that one goroutine holds at a time, step 2 would have to wait
for step 3 or the reload would need extra code to notice the change. The swap does
both jobs. Its cost is repeated work, which is fine while changes are rare.

`go test -race` watches every memory access and reports two goroutines using the
same data without protection. It finds only what a test really runs, so
`rules_test.go` runs reads, reloads and changes at the same moment.

## Decisions worth questioning

- **Only a hash of the key is saved.** For passwords a fast hash such as SHA-256
  would be a mistake, because people choose guessable ones. Nobody can guess 32
  random bytes.
- **401 never says why.** Unknown and revoked keys get the same answer, so a
  stranger learns nothing.
- **Unreadable data keeps the old rules.** If a reload fails, the last good rules
  stay. At startup there are none yet, so the service refuses to start and the host
  keeps the previous version running.
- **The rules are reread 1 and 5 minutes after starting, then never.** During a
  deployment the old copy can still save a change that the new copy has not seen.
  Rereading forever would keep the database awake.

## Try it

1. In `Reload`, put the new entries into the current snapshot instead of making a
   new one, and run `go test -race ./internal/rules` (it needs a C compiler). What
   does the race detector report, and what would a user have seen?
2. In `sdk_keys.sql`, remove `WHERE revoked_at IS NULL`, generate the code again
   and run the tests. Which ones notice?
3. In `replace`, use `m.current.Store(made)` instead of `CompareAndSwap` and always
   return. Which tests fail, and what would each failure mean for a real stop?
