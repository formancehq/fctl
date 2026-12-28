# Membership API proxy

`fctl cloud proxy` starts a local HTTP server that adds authentication to
requests to the Membership API. It is the control plane counterpart of
`fctl stack proxy`, which gives access to one stack.

```sh
fctl cloud proxy --organization <organization-id>
curl http://localhost:55002/me
curl http://localhost:55002/organizations/<organization-id>/stacks
```

The target is the Membership URI of the current profile. Paths are those of
`openapi/membership.yaml`, without the `/api` prefix.

| Flag | Default | Effect |
| --- | --- | --- |
| `--organization` | default or only organization of the profile | Organization that the proxy authenticates for |
| `--port` | `55002` | Local port. `fctl stack proxy` uses `55001`, so both can run together |
| `--allowed-origins` | none | Origins that can call the proxy from a browser. CORS is disabled without this flag |

## Tokens

- Routes under `/organizations/<organization-id>` use the organization token.
- All other routes use the membership token of the profile. To call the routes
  of another organization, start a proxy with its ID.

`fctl` authenticates before the server starts, and can open the browser at that
time. While the proxy runs, it refreshes expired tokens and writes them to the
profile. If a refresh fails, the proxy answers `502`. Run a `fctl` command for
the same organization to authenticate again. The proxy then reads the new token.

## Access

The proxy has the rights of the logged-in user, writes included, and asks for no
confirmation. It listens on `127.0.0.1` only. It answers `403` to browser
requests that write from an origin outside `--allowed-origins`. The value `*`
turns this check off.
