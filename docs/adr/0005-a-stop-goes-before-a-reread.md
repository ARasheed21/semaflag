# 5. A stop goes before a reread that is running

**Status:** accepted, 29 December 2026

**Context.** After each deployment the service rereads all rules from the
database twice. One reread can take up to 30 seconds, but a stop must arrive
within 15, and older rules must never replace it.

**Options.** Let the stop wait for the reread, let the stop go first, or reread
everything after each change.

**Decision.** The stop goes first. Memory changes at once, and a reread that
started earlier is thrown away and done again. Every flag carries its version, so
the newer of two changes stays, whichever arrives first.

**How.** Memory is one snapshot that is never edited. Whoever wants to replace it
must name the snapshot they started from, and is refused if it is no longer the
current one. This needs no lock, so nothing can wait for one.

**What we give up.** Rereads are repeated when changes arrive. If changes never
paused for the 30 seconds that a reread may take, it would give up and log an
error, and memory would keep the changes it was given directly.
