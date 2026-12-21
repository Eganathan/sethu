# Tables and their REST API

1. In a project, open **Tables**, **New table**.
2. Add fields. Tick **Filter**, **Sort** or **Search** for what you will query,
   and **Unique** where a value must not repeat.
3. **Save draft**, then **Publish**. A published version never changes.
4. The **REST API** tab shows the address and ready `curl` commands. The
   project's **API** page documents every address, field, answer and error, and
   downloads as Markdown to hand to a teammate or an assistant.

Field types: text, integer, decimal (sent as text, such as `"12.50"`),
boolean, date, datetime, email, choice, json.

```bash
B=https://your-domain/api/v1/blog/posts
curl -X POST $B -H "X-API-Key: $KEY" -H "Idempotency-Key: once-1" -d '{"title":"Hello"}'
curl "$B?filter.state=live&sort=-views&page_size=20" -H "X-API-Key: $KEY"
curl -X PATCH $B/ID -H "X-API-Key: $KEY" -H 'If-Match: "r1"' -d '{"title":"Hi"}'
```

## Changing a table

Edit the fields and publish: you get version 2 at `/api/v2/...`, and version 1
keeps working. A field's type cannot change, and a new required field needs a
default. Retire an old version when nothing calls it.

## Who can reach it

| Choice | Read | Write |
|---|---|---|
| Private | you and project keys | you and project keys |
| Personal | a signed-in person, their own rows | the same |
| Shared | any signed-in person, every row | you and project keys |
| Public | anyone | you and project keys |

**Refuse API keys** leaves a table to sign-in (and you): use it when only
people, never scripts, should reach it.

**Public shows every field of every row to the whole internet.**
