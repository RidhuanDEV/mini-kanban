# Architecture

## One request

```mermaid
flowchart LR
  Client --> Pipeline["Pipeline from the registry"]
  Pipeline --> Handler["Handler: translate only"]
  Handler --> Service["Service: rules and transaction"]
  Service --> Data["sqlc"]
  Service --> Audit["Audit entry, same transaction"]
```

| Part | Where |
|---|---|
| Endpoint registry | `internal/httpapi/registry.go` |
| Pipeline | `internal/httpapi/registration.go` |
| Input rules | huma tags on the input types in `internal/httpapi/types.go` and `internal/model/model.go` |
| Business rules | `internal/<name>/service.go` |
| Migrations | `internal/db/` |

The pipeline checks in this order: token signature, rate limit, user status, permission, query parameters, input. Startup fails when a route has no registry entry, so no endpoint can run without its rules.


## Access checks

A token says who is calling. It never says what they may do. Every request loads the user's status and role permissions.

## Sessions

Access tokens last 15 minutes. A refresh token works once. Using it twice ends the whole session, because someone may have copied it. Deleting a user or changing their role ends all their sessions.

## Writes

- A required audit entry is saved in the same transaction as the change. If it fails, the change is undone.
- Email, files and other network calls stay outside transactions.
- Work that depends on saved data, such as clearing a cache, runs after the commit.

## When something fails

| Failure | Effect |
|---|---|
| Database down | `/ready` fails and requests answer 503 |
