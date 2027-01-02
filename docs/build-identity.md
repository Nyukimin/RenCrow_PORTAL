# PORTAL build identity wiring

The shared schema and validation contract are maintained in the [RenCrow_EcoSystem build identity specification](https://github.com/Nyukimin/RenCrow_EcoSystem/blob/main/docs/build-identity.md). This file records only PORTAL's local endpoint, CLI, and catalog artifact connections.

## Endpoints and CLI

The PORTAL health handlers include `build` only when the request includes `?include_build=1`:

- `GET /health/live?include_build=1`
- `GET /health/ready?include_build=1`

All command entrypoints under `cmd/` accept `--build-info` as their sole argument and print the process snapshot as JSON before normal command work begins.

## Catalog artifacts

| Artifact | Main package |
| --- | --- |
| `rencrow-portal` | `github.com/Nyukimin/RenCrow_PORTAL/cmd/rencrow-portal` |
| `rencrow-portal-verify` | `github.com/Nyukimin/RenCrow_PORTAL/cmd/rencrow-portal-verify` |

Ordinary local builds do not set `BuildID` or `BuiltAt`; those JSON fields remain empty and are treated as unknown. Use the owner CI build or the pinned Tools build identity helper for an authoritative stamped artifact.
