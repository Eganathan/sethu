---
title: Ask an AI model
---

Sethu can hold your Gemini API key and answer questions for your projects, so
no app or agent needs the key itself.

1. Make a key in [Google AI Studio](https://aistudio.google.com/apikey).
2. In **Settings**, under **AI model**, save it, then ask a test question.
3. In a project, make a key with **Ask the AI model**.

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

This asks one question and returns one answer. It cannot change files or run
anything.
