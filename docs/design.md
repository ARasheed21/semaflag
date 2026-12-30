# Design for the first release

Semaflag is one Go service with one PostgreSQL database. Each application keeps its own copy of the rules and decides in its own memory, so a flag check needs no network and Semaflag can stop without stopping anyone.

Confirmed on 28 December 2026. The six choices and the failure table matter most; the rest follows from them.

```mermaid
flowchart LR
    you["You, with semactl"] -->|"change or stop a flag"| api
    subgraph semaflag["Semaflag, one Go service"]
        api["Management API"] --> memory["Rules in memory"]
    end
    api -->|"change and history, saved together"| db[("PostgreSQL")]
    subgraph marketplace["Marketplace API"]
        code["Marketplace code"] -->|"no network"| sdk["Semaflag SDK<br/>own copy of the rules"]
    end
    sdk -->|"every 10 s: any change?"| memory
```

Your changes enter on the left. The marketplace only ever reads, on the right.

## Six choices

| Choice | Why | What it costs | Instead of |
| --- | --- | --- | --- |
| 1. One service | One user, one application, free hosting | Everything restarts together | Several services with a message queue, planned for later |
| 2. The application decides in memory | Fast, and works when Semaflag is down | Each language needs an SDK that decides exactly the same way | Asking Semaflag on every check |
| 3. The SDK asks every 10 seconds | Simple, repairs itself, and meets the 15-second target | Constant small traffic, which keeps hosting awake | Pushing changes over an open connection, planned for later |
| 4. SDK requests are answered from memory, never the database | The free database can sleep | A change must update memory as well as the database | Reading the database each time |
| 5. A formula decides percentages: SHA-256 of the flag’s random text plus the ID | Same person, same answer, with nothing stored | Changing the kind of ID reshuffles everyone | Storing an answer per person |
| 6. Few libraries: Go’s own HTTP router, `pgx`, `sqlc`, `goose` | Less to learn, update and trust | A little more code of our own | A web framework and an ORM |

## How a stop reaches the marketplace

1. You run `semactl` to turn the flag off. No confirmation is asked, and it works even if someone else has just changed the flag.
2. Semaflag saves the new state and the history record in one transaction. Either both are saved or neither is.
3. After the save, it replaces the rules in memory, and only then tells you it worked.
4. Within about 10 seconds the SDK asks for changes and receives the new rules. The SDK calls `GET /v1/sdk/rules` with its key and the ETag, a fingerprint of the rules it already has. If nothing changed, the answer is an empty “304 Not Modified”.
5. The next flag check in the marketplace says off.

Other changes also send the version you were looking at. If someone saved first, yours is refused with a conflict, and you look again.

## How one decision is made

The steps run in this order, and the first match wins:

1. An override in the application’s settings is used if there is one.
2. If there are no rules yet, the flag is unknown, or its type is wrong, the default in the code is used.
3. If the flag is off and its off value exists, everyone gets that value, even if this version of the SDK does not understand its rules.
4. If the flag contains anything this version does not understand, or its settings are broken (for example, a value that does not exist), the default in the code is used.
5. The first rule whose conditions all match decides.
6. If no rule matches, the flag’s own default decides.

A rule or default gives one value, or a percentage. For a percentage, the SHA-256 result becomes a number from 0 to 9,999, and 10% means “below 1,000”. Raising it to 30% keeps everyone below 1,000 in. A person without an ID is left out.

This formula was tested on 100,000 random IDs with three different random texts. A 10% rollout gave 10.00% to 10.07%, and nobody dropped out at 30%. Go, Python and JavaScript gave identical results on four sample IDs, including an Arabic one.

## When something fails

| What fails | What marketplace users see | What happens |
| --- | --- | --- |
| Semaflag is down | No change | The SDK keeps its last rules and retries, waiting up to 60 seconds between tries |
| Semaflag is down and you must stop a feature | It stops after the restart | Set the override in the marketplace’s settings and restart it. For price suggestions, the admin setting is quicker |
| The database is down | No change | Rules are still served from memory. Changes are refused with a clear error |
| The marketplace restarts while Semaflag is down | The default in the code | A stopped flag can come back on. Already accepted for `price-suggestions` |
| A saved rule is invalid | No change | The whole change is refused before saving |
| A saved rule is valid but wrong | The wrong people get the feature | Preview shows it before saving. Turn the flag off, or restore the earlier settings from history |
| The connection breaks during a save | Either old or new state | Semaflag rereads the database and tells you which one was saved |
| A deployment runs two copies briefly | Possibly older rules, for up to 5 minutes | The new copy rereads the database 1 and 5 minutes after starting |
| The database is lost | No change while applications keep running | Restore from the daily backup |

## Security

- **Two kinds of key.** An SDK key reads the rules of one environment and changes nothing. An admin token makes changes, and its name appears in the history.
- **Keys are shown once.** Only a SHA-256 hash is stored, which is safe because each key is 32 random bytes. SDK keys start with `semaflag_sdk_`, so people and leak scanners recognise them.
- **A stolen SDK key** exposes that environment’s rules, including provider IDs. Create a second key, switch the marketplace to it, then revoke the first.
- **A stolen admin token** can change every flag. Revoke it with `semaflag token revoke` on your own computer, then check the history for its name.
- **History is protected by the database.** The service’s database user can add history but cannot change or delete it. A second database user, used only to update the tables before a deployment, owns them.
- **Only the owner makes admin tokens.** You create and revoke them with a command that uses the database owner's login. The service's own login can read their hashes but cannot add or change one.
- **An admin token's name is used once.** Revoked tokens keep their row and both dates, so a name in the history always means one token.
- **IDs only.** An `@` is refused in rule IDs, attribute names, compared values and variant names. The content a variant returns may contain one, because a support address there can be right. Keeping personal emails out of that content, and people’s names out of everything, relies on you.
- **Limits.** Repeated failed sign-ins from one address are slowed down (built together with admin tokens), request sizes are capped, and everything uses HTTPS.
- **Security level.** OWASP ASVS level 1 is proposed as the checklist for this release.

## Data

| Table | Holds |
| --- | --- |
| `projects`, `environments` | One project per application; development and production in each |
| `flags` | Name, type, and the random text used for percentages. Shared by all environments |
| `flag_configs` | On or off, values, rules, default and version, for each flag in each environment |
| `sdk_keys`, `admin_tokens` | Hashes, never the keys |
| `audit_logs` | Who, when, what, before and after |

Rules are stored as one JSON document per flag and environment, because they are always read and saved as a whole. The cost is that the database cannot easily search inside them, which the first release does not need.

Neon’s free plan keeps only [6 hours of restore history](https://neon.com/docs/introduction/plans.md), so it cannot meet the 24-hour target alone. A daily backup runs from a **private** repository, because the main one is public and the backup contains provider IDs.

## What changed from your original PRD

| Original | Now | Why |
| --- | --- | --- |
| MurmurHash3 for percentages | SHA-256 | Built into Go and Python, so the marketplace needs no extra package. One check took under 1 microsecond in Python |
| `chi` router | Go’s own router | It has supported [methods and path values](https://go.dev/blog/routing-enhancements) since Go 1.22 |
| “Ends with” and “contains” rules | Removed | Mainly useful for emails, which rules no longer hold |
| Reread the database after each save | Update memory with what was just saved | Removes a case where a stop is saved but not live |
| `POST /v1/evaluate` for other languages | Later | Nothing uses it yet; preview covers testing |
| Metrics page | Later | Logs and health checks are enough for one service |

## The main risk: free hosting

**Checking every 10 seconds will keep both Semaflag and the marketplace awake all month.** Railway lets a service sleep only after [5 to 10 minutes without outbound traffic](https://docs.railway.com/deployments/serverless), and replies count as outbound. If the shared $5 runs out, [all services stop until the next month](https://docs.railway.com/pricing/free-plan), including the marketplace.

Memory costs [$10 per GB a month](https://docs.railway.com/pricing/plans), so $5 pays for about 500 MB always awake, before any processor time. Whether both services fit depends on how much the marketplace uses today.

- **The spike measures this first,** before any feature is built.
- **If it does not fit:** the SDK stops asking when the marketplace is quiet, so both can sleep. The cost is that the first check after a quiet period may use old rules, and a stop could miss it.
- **If that is still too much:** find another host that needs no payment card.

## Where each requirement is met

| Requirement | Met by |
| --- | --- |
| R1 Flags, R2 Targeting, R3 Percentages | Decision steps, `flags` and `flag_configs` |
| R4 Stop, R5 Answers in memory | How a stop travels, failure table |
| R6 Same answers | One file of test cases that both Go and Python must pass |
| R7 History, R8 No lost edits | One transaction, version check, protected table |
| R9 Keys | Security |
| R10 Command line | `semactl`, using the management API |
| R11 Marketplace | Python SDK, and `setting AND flag` in the marketplace |

## Check yourself

An interviewer could ask you any of these. Try each one before opening the answer.

- Why can the marketplace keep working when Semaflag is down?

  It decides from its own copy of the rules. Semaflag is needed only to receive changes.
- Why not push changes instantly instead of asking every 10 seconds?

  Pushing needs open connections, reconnection and recovery of missed messages. Asking repairs itself on the next try, and 15 seconds is fast enough here.
- Why does each flag have its own random text?

  Without it, the same people would be the first 10% of every rollout.
- Why save the history in the same transaction as the change?

  Otherwise a crash between the two could leave a change with no record, or a record of a change that never happened.
