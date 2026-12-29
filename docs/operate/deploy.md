# Deploying Semaflag

Railway runs the service and Neon holds the database. Both are on free plans and
neither may be given a payment card.

## First time

**1. Create the database in Neon**

1. Create a new project named `semaflag`, in the region nearest to the
   marketplace's Railway region. Keep it separate from the marketplace's database.
2. Open **Connect** and switch **Connection pooling** off. Updating the tables
   needs a direct connection.
3. Copy the address and change `sslmode=require` to `sslmode=verify-full`, so the
   service also checks that it is talking to the real server.

The address contains a password. It goes into Railway and nowhere else: not in
chat, not in a file in this repository.

**2. Create the service in Railway**

1. In the marketplace's project, add a service from the GitHub repository
   `semaflag`.
2. Add the variable `DATABASE_URL` with the address from Neon.
3. In the service's settings, turn on **Wait for CI**, so a commit that fails its
   checks is never deployed.
4. Under networking, generate a domain.

**3. Check it**

Open `https://<your domain>/healthz`. An empty page with status `204` is correct.
The log should contain `database is up to date` and then `ready`.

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

After the first day and the first week, check the project's cost against the
[decision rule](../evidence/hosting.md#decision-rule).
