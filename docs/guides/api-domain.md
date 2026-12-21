# A separate API domain

Give your apps short addresses on their own name, such as
`https://api.example.com/blog/v1/posts`.

1. Point the name at your server, as you did the first one (DNS and your proxy,
   same port).
2. In **Settings**, set **API domain**. Save it while using your other name.

On that domain there are only the data addresses and `/healthz`:

| Address | Is |
|---|---|
| `/{project}/v1/{table}` | a table |
| `/{project}/store/{collection}/{key}` | a stored item |
| `/{project}/hooks/{name}` | a webhook |
| `/{project}/jobs/{name}/run` | run a job now |
| `/{project}/docs` | the project's API reference |

**Your owner key is refused on this domain**: apps use project keys or sign-in.

The UI and management are not served there, and the long addresses keep working
on your other name. Your proxy must pass on the name that was called; most do.
If it does not, and it sends `X-Forwarded-Host`, turn on the proxy setting under
Blocked addresses.
