# Deploying Semaflag

Railway runs the service and Neon holds the database. Both are on free plans and
neither may be given a payment card.

## First time

**1. Create the database in Neon**

1. Create a new project named `semaflag`, in the region nearest to the
   marketplace's Railway region. Keep it separate from the marketplace's database.
   The current one is in Frankfurt.
2. Open **Connect** and switch **Connection pooling** off. Updating the tables
   needs a direct connection.
3. Copy the address and change `sslmode=require` to `sslmode=verify-full`, so the
   service also checks that it is talking to the real server.

The address contains a password. It goes into Railway and nowhere else: not in
chat, not in a file in this repository.

**2. Create the service in Railway**

The settings live in Railway, because new services [can no longer read
them](https://docs.railway.com/config-as-code) from a `railway.json` file.

1. In the marketplace's project, add an empty service named `semaflag`.
2. Add two variables. `MIGRATE_DATABASE_URL` is the address from Neon, whose login
   owns the tables. `DATABASE_URL` is the same address with the login
   `semaflag_app`, which cannot change the history (see below).
3. Set these before connecting the repository, so that the first deployment
   already uses them:

   | Setting | Value |
   | --- | --- |
   | Pre-deploy command | `/semaflag migrate` |
   | Pre-deploy timeout | 120 seconds |
   | Healthcheck path | `/healthz` |
   | Healthcheck timeout | 60 seconds |
   | Draining time | 15 seconds, more than the 10 the service gives running requests |
   | Region | the same as the marketplace |

4. Connect the GitHub repository `semaflag`, branch `main`. This deploys it.
5. Turn on **Wait for CI**, so a commit that fails its checks is never deployed.
6. Under networking, generate a domain.

**3. Check it**

Open `https://<your domain>/healthz`. It should show `ok`.
The log should contain `database is up to date` and then `ready`.

## The login that cannot change the history

Make it once, after the tables exist, in Neon's SQL editor. Do not use Neon's own
"add role" button: it gives the login rights over every table.

```sql
CREATE ROLE semaflag_app LOGIN PASSWORD 'a long random password';
GRANT semaflag_service TO semaflag_app;
```

The first deployment needs the tables before this login can exist, so start with
the owner's address in both variables and change `DATABASE_URL` afterwards.

Both addresses are visible to the running service, so this protects the history
from mistakes and injected SQL, not from someone who takes over the server.

## Admin tokens

An admin token will let its holder change every flag, once the management API
exists. Create and revoke tokens on your own computer, with the owner's address
(the one in `MIGRATE_DATABASE_URL`). Use PowerShell, in the repository's folder,
and run one block at a time.

**1. Give the address.** Run this line alone, then paste the address when it asks.
`Read-Host` keeps the password out of PowerShell's saved command history.

```powershell
$env:MIGRATE_DATABASE_URL = Read-Host "Owner's address"
```

**2. Create a token**

```powershell
go run ./cmd/semaflag token create ahmed
```

**Or revoke one,** only when it must stop working. This cannot be undone.

```powershell
go run ./cmd/semaflag token revoke ahmed
```

**3. Forget the address,** every time you finish.

```powershell
Remove-Item Env:MIGRATE_DATABASE_URL
```

The token is shown once, so put it in a password manager straight away. Each name
works once, even after revoking: to replace a token, choose a new name such as
`ahmed-2`.

| What you see | Meaning |
| --- | --- |
| `already exists` | The name was used before, perhaps by a revoked token |
| `not found` | No working token has this name |
| `permission denied` | This is the service's address, not the owner's |

## What each deployment does

1. Railway builds the `Dockerfile`.
2. It runs `semaflag migrate`. If that fails, nothing is deployed.
3. It starts the new version and waits for `/healthz`. The new version answers
   only after it has read its data, so a broken one never replaces a working one.
4. It stops the old version, which first finishes the requests it is answering.

## If something is wrong

| What you see | Meaning | What to do |
| --- | --- | --- |
| The deployment stops before starting | The tables could not be updated | Read the log of the pre-deploy step |
| `DATABASE_URL is not set` | The variable is missing | Add it and deploy again |
| `open the database` | Wrong address, or Neon is down | The previous version keeps running. Check the address, then Neon's status |
| A new version works badly | A mistake that the checks missed | Use **Rollback** on the previous deployment in Railway. Tables are not rolled back, so a table change must always work with the version before it |

One "healthcheck failed: connection refused" line right after the start is normal:
Railway asked before the service was ready, and asks again.

The cost and the limits of the free plan are in the
[hosting evidence](../evidence/hosting.md).
