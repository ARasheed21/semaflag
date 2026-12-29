# 4. Use the standard library where it is enough

**Status:** accepted, 28 December 2026

**Context.** Go is new to the owner, and every library must be learned, updated
and trusted.

**Decision.** Go's own HTTP router and logger, `pgx` for PostgreSQL, `sqlc` to
turn SQL into typed Go code, and `goose` for database changes. No web framework
and no ORM.

**What we give up.** A little more code of our own, such as sign-in checks and
error answers, and the ready-made extras that a framework brings.
