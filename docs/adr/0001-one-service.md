# 1. Start with one service

**Status:** accepted, 28 December 2026

**Context.** There is one user, one application and free hosting. The original
plan had four services and a message queue.

**Options.** Several services from the start, or one service with clear internal
packages.

**Decision.** One Go service. Deciding a flag is a separate package with no
database, network or clock, so it can move out later unchanged.

**What we give up.** Everything restarts and scales together, and there is no
practice with gRPC or streaming until a later release.
