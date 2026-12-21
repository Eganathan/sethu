# Store items that expire

JSON values under `collection/key`, with no fields to declare. Good for
sessions, one-time codes, caches and feature flags.

Make a key with `store.read` and `store.write`, then:

```bash
S=https://your-domain/api/v1/projects/blog/store
curl -X PUT $S/sessions/user-1 -H "X-API-Key: $KEY" -d '{"value":{"name":"A"},"ttl":600}'
curl $S/sessions/user-1 -H "X-API-Key: $KEY"
curl "$S/sessions?prefix=user-" -H "X-API-Key: $KEY"
curl -X DELETE $S/sessions/user-1 -H "X-API-Key: $KEY"
```

- `ttl` is in seconds; leave it out to keep the item.
- An expired item is gone from every read at once; a daily cleanup frees space.
- A value is at most 256 KB. A project's store and tables share 25 MB
  (change it in Settings).
