# Can free hosting carry it?

**Yes, by estimate: about $3 a month or less out of the $5 allowance, so the
design stays.** The real bill is checked after the first deployment, because
part of this estimate is read from a chart.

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

## The marketplace's share

Read from its Railway usage page on 29 December 2026.

| What | Result |
| --- | --- |
| Average memory, including short peaks | about 0.2 to 0.25 GB |
| Expected month at that rate | up to about $2.80 |
| With Semaflag at $0.30 | **up to about $3.10** |

The page does not show when the billing period began. The averages come from
measuring the chart, so they are rough. The processor chart suggests a longer
period, which would make the month cheaper, so the higher estimate is used.

## Still to check

- The real cost, one day and one week after the first deployment. Above a rate
  of $4 a month, the rule below applies.

## Decision rule

| Expected total | What we do |
| --- | --- |
| $4 or less | Keep the design |
| Over $4 | The SDK stops asking while the marketplace is quiet, then measure again |
| Still over $4 | Look for another host that needs no payment card |
