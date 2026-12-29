# Can free hosting carry it?

**Yes: about $3 a month out of the $5 allowance, with both services always
awake.** Measured on Railway after the first deployment on 29 December 2026. The
bill still has to confirm it.

## Question

The SDK asks for changes every 10 seconds. On Railway's free plan that keeps
both services awake, and they share $5 of usage a month. If it runs out, both
stop until the next month.

## Measured on 28 December 2026

`spike/hosting` on a Linux development machine, with a 500-flag ruleset of 39 KB
and 20,000 "anything new?" requests in a row:

| What | Result |
| --- | --- |
| Memory after start | 8 MB |
| Highest memory | 13 MB |
| Processor time per request | about 0.1 ms |
| Size of an unchanged answer | 140 bytes, before HTTPS overhead |

## What that costs in a 30-day month

Railway's prices on that date: memory $10 per GB, processor $20 per vCPU, and
outgoing traffic $0.05 per GB, each per month.

| What | Semaflag, one application asking every 10 seconds |
| --- | --- |
| Requests | 259,200 |
| Memory, always awake | about $0.13 |
| Processor | under $0.01 |
| Outgoing traffic | under $0.01 |

The real service will also hold database connections and more code. At a guess of
30 MB it would cost about $0.30.

## Measured on Railway, 29 December 2026

| What | Marketplace | Semaflag |
| --- | --- | --- |
| Memory while awake | 258 MB | 17 MB |
| Processor | 0.015 vCPU | almost none, no traffic yet |
| Always awake for a month | about $2.80 | about $0.20 |

Together that is **about $3.00**. The marketplace sleeps when nobody visits, so it
has cost only $0.50 in its first 17 days. Regular checks will end that sleep,
which is why the always-awake number is the one that counts.

## Limits to remember

- **The project is still on Railway's one-time trial**, which started on 12
  December 2026 and lasts 30 days. When it ends, [all services
  stop](https://docs.railway.com/pricing/free-plan), the marketplace included,
  until the workspace is moved to the Free plan and the services are deployed
  again. Do this before 11 January 2027.
- **The Free plan allows 0.5 GB of memory for each service.** The marketplace used
  at most 268 MB between 27 and 29 December.

## Still to check

- The real cost one week after the Python SDK starts asking every 10 seconds.
  Above a rate of $4 a month, the rule below applies.

## Decision rule

| Expected total | What we do |
| --- | --- |
| $4 or less | Keep the design |
| Over $4 | The SDK stops asking while the marketplace is quiet, then measure again |
| Still over $4 | Look for another host that needs no payment card |
