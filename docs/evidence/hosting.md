# Can free hosting carry it?

**Not settled yet.** Semaflag itself is cheap. The answer depends on how much
memory the marketplace uses once regular checks keep it awake all month.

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

## Still to measure

- The marketplace's average memory, from Railway's usage page. Together both
  services must average well under 500 MB.
- The same test on Railway, because its own numbers decide the bill.

## Decision rule

| Expected total | What we do |
| --- | --- |
| $4 or less | Keep the design |
| Over $4 | The SDK stops asking while the marketplace is quiet, then measure again |
| Still over $4 | Look for another host that needs no payment card |
