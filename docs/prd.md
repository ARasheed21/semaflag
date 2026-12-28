# Semaflag PRD

28 December 2026

Semaflag is a feature flag service: it lets applications turn features on and off, for everyone or for chosen users, without a redeploy. The first release ends when one real flag runs on the live Tour Packages Marketplace.

This version says what to build and how we will know it works. How to build it is decided in the design phase.

## Problem and users

Turning off a broken feature today needs a code change and a redeploy. Checking a flag in a database on every request is slower and adds one more thing that can fail.

| User | Will be able to |
| --- | --- |
| Engineer or release manager (you, at first) | Turn a feature on for chosen people or a percentage, stop it quickly, and see who changed what |
| Application (the marketplace, at first) | Ask “is this on for this person?” and always get a fast, safe answer |

**First real use:** the marketplace shows providers suggested prices. An admin setting turns that on or off for everyone. Semaflag adds turning it on for chosen providers or a percentage of them, and the admin setting stays the master switch.

**Learning goal, equally important:** learn Go now, then gRPC, event streaming and experiment statistics in later releases.

## Success measures

- **Works:** you turn `price-suggestions` off and on for one test provider on the live marketplace, with no redeploy. Target date: *4 January 2027*.
- **Must not get worse:** marketplace errors and outages caused by Semaflag stay at zero, including when Semaflag is stopped.
- **Learned:** you can explain every part of the Go code, and its main tradeoff, without help.

## Scope

| Capability | First release? | Why |
| --- | --- | --- |
| Projects and environments | Yes | Keeps test and live flags apart |
| True/false and multi-value flags | Yes | True/false is built first, because the marketplace needs only that |
| Targeting rules and percentage rollouts | Yes | This is what the admin setting cannot do |
| Kill switch and change history | Yes | The safety reasons for having flags |
| Command line tool | Yes | The way you manage flags at first |
| Python SDK | Yes | The marketplace backend is Python |
| Web dashboard (Next.js) | Later | The command line is enough for one user |
| Streaming with NATS and gRPC, Go SDK | Later | Needs a working system to compare with |
| A/B experiments | Later | Needs streaming, signed-in users and enough traffic |
| GraphQL | Decide later | Nothing needs it yet |

**Not building:** several organizations, roles, single sign-on, multi-region databases, automatic rollouts, billing, or an SDK that runs in the browser.

## Requirements

| ID | What it does | Accepted when | On failure |
| --- | --- | --- | --- |
| R1 | You create, change, archive and restore flags, with separate settings per environment | A new flag is off everywhere, and a change in development does not affect production | An invalid setting is refused and nothing changes |
| R2 | You target people with rules | A chosen provider gets the feature and others do not | If a fact about the person is missing, the condition does not match |
| R3 | You release to a percentage | Over 100,000 IDs, 10% gives between 9.5% and 10.5%. Raising it to 30% removes nobody | Someone with no ID is left out of the rollout |
| R4 | You stop a feature quickly | Turning a flag off reaches the application within 15 seconds, even if someone else just changed that flag | If Semaflag is down, an override in the application’s own settings stops the feature |
| R5 | The application gets an answer from its own memory | A flag check makes no network call and never raises an error | It uses the last good rules, or the default in the code if it has none |
| R6 | Every implementation decides the same way | Go and Python give the same answer to every shared test case in CI | The build fails |
| R7 | You see who changed what and when | Every change has a record that cannot be edited or deleted | If the record cannot be written, the change is not saved |
| R8 | Two people’s edits do not overwrite each other | Of two saves at the same moment, one succeeds and the other reports a conflict | The rejected save changes nothing |
| R9 | Each application has its own key | A key reads one environment only, can be replaced without downtime, and stops working once revoked | An unknown or revoked key gets no data |
| R10 | You manage flags from the command line | You can preview a decision for one person. A production change shows the difference and asks first; turning off does not ask | The tool says what failed and what did not change |
| R11 | The marketplace uses one flag | `price-suggestions` works for one test provider on the live site | With Semaflag stopped, the marketplace still starts and works |

## Quality targets

The first three win when targets conflict. That ranking is a proposal for you to confirm.

| Quality | Target | How we will prove it | Source |
| --- | --- | --- | --- |
| 1. Marketplace safety | It starts and works while Semaflag is down | Stop Semaflag in tests and once on the live system | Your PRD |
| 2. Correct decisions | Go and Python agree on 100% of shared cases | CI on every pull request | Your PRD |
| 3. Security | One key opens one environment. Logs never hold keys, IDs or attributes | Tests, secret and dependency scans, and an OWASP ASVS checklist | Your PRD; checklist proposed |
| Speed | A flag check takes under 1 ms for 99% of calls, with 500 flags | Benchmark in Go and Python | Your PRD |
| Freshness | A change arrives within 15 seconds while Semaflag is healthy, and within 60 seconds just after an outage | Test with two running processes | Your PRD |
| Data safety | No saved change is lost in a crash. After losing the database: at most 24 hours of changes lost, restored within 2 hours | A crash test and one timed restore | Restore numbers proposed |
| Load | 20 applications asking for rules at once; one is real today | Load test before release | Proposed |
| Monthly cost | $0, inside the free plans already in use | Usage pages, before and after release | Your PRD |

## Data

- **Stored:** flags, rules, hashed keys, and the change history. Rules can contain provider IDs.
- **Personal data:** provider IDs can point to a person, so treat them as sensitive. IDs and attributes checked by the application stay inside the application.
- **Never stored:** emails or names in rules. The change history can never be deleted, so they could not be removed later.
- **Public repository:** no secrets and no real user data, including in tests and examples.

## Constraints

- **Language:** Go for the service, chosen because you want to learn it. Python 3.12 or newer for the SDK.
- **Separate project:** its own public repository, `semaflag`. It never imports marketplace code, and the marketplace change is a pull request in the marketplace’s own repository.
- **Hosting:** no host that asks for a payment card. The plan is Railway, sharing the marketplace’s project and its $5 monthly allowance, and a separate free Neon database limited to 100 compute hours a month. These limits come from your PRD, checked on 26 December 2026.
- **Your computer:** Windows, with no Docker Desktop and PostgreSQL 17 installed. Everything must run without Docker.
- **Time:** *first release within one week, by 4 January 2027*.

## Risks

| Risk | Plan |
| --- | --- |
| Free hosting cannot carry it: regular checks may keep the database awake and use up its hours, or use up the allowance the marketplace depends on | **This is the spike.** Test it before building features |
| Go is new to you, and Claude can write it faster than you can learn it | Claude explains each part, and nothing merges until you can explain it too |
| Go and Python slowly drift apart | R6 blocks any merge that breaks agreement |
| The project grows too large to finish | Stop at the marketplace flag, then decide again |

## Decisions

1. **Claude writes all the Go code and explains it.** Each phase starts with a short introduction to the new ideas, and each pull request is small and says what to read first. You merge only what you can explain. This replaces the workflow’s rule that you write the first example of each pattern by hand.
2. **A stopped flag may come back on in one case:** the marketplace restarts while Semaflag is down. This is accepted for `price-suggestions`, because the admin setting still stops it for everyone. Each later flag gets its own safe default.
3. **Rules hold IDs only, never emails or names,** because the change history can never be deleted.
4. **A stop arrives within 15 seconds when Semaflag is healthy,** and within 60 seconds just after an outage.
5. **The first release is finished within one week, by 4 January 2027.** There is no daily hour target; the work follows the phases until it is done.

## Plan for the week

The dates are a guide, and a phase still ends only when its gate passes.

1. **29 December:** design agreed.
2. **30 December:** hosting spike, repository and CI.
3. **31 December:** a tiny version deployed.
4. **1 to 2 January:** features, in this order: true/false flags with history and keys, targeting and percentages, Python SDK, command line tool.
5. **3 January:** load, failure, security and restore tests.
6. **4 January:** `price-suggestions` live for one test provider.

Your review time is the tightest part of this plan. If it slips, the first things to move to a later release are multi-value flags, then the decision preview. Tests, security and the restore check are not cut.

## What was set aside from the original PRD

Nothing is lost. These parts return when their phase starts.

| Part of the original | Returns in |
| --- | --- |
| Architecture, database tables, API paths, library versions, folder layout, diagrams | Design, to compare with your own draft |
| Hash formula and its test values | Design, then as test cases in the build |
| Hosting calculations | Spike |
| Detailed limits, SDK timing, error codes | Design, then each slice |
| Working rules and lessons from the pricing engine | Project instructions and `CLAUDE.md`, when the repository is created |
| Experiments, streaming, dashboard, GraphQL | After the first release |

The original’s build order also changes. It deploys in its third phase; our workflow deploys a very small version first, so hosting problems show up early.
