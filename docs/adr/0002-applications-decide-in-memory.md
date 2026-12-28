# 2. Applications decide in memory and ask for changes every 10 seconds

**Status:** accepted, 28 December 2026. Depends on the hosting test

**Context.** The marketplace must keep working when Semaflag is down, and a stop
must arrive within 15 seconds.

**Options.** Ask Semaflag on every check, push changes over an open connection,
or keep a copy and ask regularly.

**Decision.** Keep a copy and ask every 10 seconds. Semaflag answers from its own
memory and never from the database.

**What we give up.** Each language needs an SDK that decides identically. The
regular questions keep both services awake on Railway. If the free allowance
can't carry that, the SDK will stop asking while the application is quiet.
