---
title: Ask an AI model
---

Sethu can hold your Gemini API key and answer questions for your projects, so
no app or agent needs the key itself.

1. Make a key in [Google AI Studio](https://aistudio.google.com/apikey).
2. Under **Connections**, **AI model**, save it, then ask a test question.
3. Under **Settings**, **Sethu keys**, make a key with **Ask the AI model**.
   A project key with that permission works too.

```bash
curl -X POST https://your-server/api/v1/ai \
  -H "X-API-Key: $SETHU_KEY" \
  -d '{"prompt":"Review this: ...","system":"You are a blunt reviewer."}'
```

It uses `gemini-helium` with low thinking until you name another model.
The answer has `text`, `model`, `status` and the tokens used. `status` is
`incomplete` when the answer was cut short.

**Cost and privacy.** Each call is billed to your Google account, so there is a
limit of 50 a day until you change it. Sethu asks Google not to keep the
request. On the free tier Google may still use what you send to improve their
products: send nothing private unless billing is on.

**Free tier.** A key from a Google project without billing cannot be charged.
When its limit is reached you get `PROVIDER_LIMIT`: wait, or turn on billing.

## Quick decisions

For a yes or no, a choice or a score, ask the decision model. It writes no
text: it says how likely each answer is.

```bash
curl -X POST https://your-server/api/v1/ai/decide \
  -H "X-API-Key: $SETHU_KEY" \
  -d '{"input":"Checkout fails for everyone",
       "questions":{"urgent":{"type":"noul","instructions":"Is this urgent?"}}}'
```

`noul` is yes or no; `choice` and `score` also take `criteria`, as in
[Google's guide](https://aistudio.google.com/docs/decisions-api). Up to 20
questions make one call. There is no option to stop Google keeping these.

Neither call can change files or run anything.

## A second opinion for your agents

To let a coding agent or assistant ask your server:

1. Put Sethu on a public `https` address.
2. Under **Settings**, **Sethu keys**, make a key with **Ask the AI model**,
   and **Post announcements** if the agent may post. One key can serve all your
   agents; make more if you want to delete one on its own.
3. Give the agent the key as an environment variable, never in a prompt or a
   file that gets committed.

Then tell the agent:

> For a second opinion, POST to `https://your-server/api/v1/ai` with the header
> `X-API-Key: $SETHU_KEY` and `{"prompt": "...", "system": "..."}`. Put
> everything it needs in the prompt: it remembers nothing between calls. Send
> nothing private. On `PROVIDER_LIMIT`, `DAILY_LIMIT` or a busy model, carry on
> without it.

Or give it the [API description](https://raw.githubusercontent.com/Eganathan/sethu/master/docs/openapi.json), which covers
asking and posting.

All keys share one daily limit.
