# Semaflag

A feature flag service in Go, with a Python SDK. Applications turn features on
and off, for everyone or for chosen users, without a redeploy. They decide in
their own memory, so they keep working when Semaflag is down.

**Status:** the service starts, connects to its database and can be deployed. It has no
flags yet.

- [What it does and how we know it works](docs/prd.md)
- [How it is designed](docs/design.md)
- [Decisions and what each one costs](docs/adr/)
- [How to deploy it](docs/operate/deploy.md)
- [Learning notes on Go](docs/learn/)
