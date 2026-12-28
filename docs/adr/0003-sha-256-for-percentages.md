# 3. Use SHA-256 to decide percentages

**Status:** accepted, 28 December 2026

**Context.** The same person must always get the same answer, in Go and Python,
without storing an answer per person.

**Options.** MurmurHash3, which is faster but needs an extra package in each
language, or SHA-256, which both standard libraries include.

**Decision.** Take the first 4 bytes of `SHA-256("rollout:" + salt + ":" + id)` as
a big-endian number, modulo 10,000. A person is in a rollout when that number is
below the percentage times 100.

| Salt | ID | Number |
| --- | --- | --- |
| `s1` | `user-1` | 6794 |
| `s1` | `user-2` | 1835 |
| `s1` | `مستخدم-1` | 8352 |
| `k7Qm2xVb` | `11111111-1111-4111-8111-111111111111` | 2596 |

Go, Python and JavaScript agree on these values.

**What we give up.** Some speed, which doesn't matter here: one call took under
1 microsecond in Python, and the target for a check is 1 millisecond.
