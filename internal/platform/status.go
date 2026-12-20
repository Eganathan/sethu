package platform

import "net/http"

// statusPage is the only HTML surface in phase 1: a plain status card.
// It follows design.eknath.dev: token variables (never raw hex in rules),
// dark default with light from the same names, Manrope headings / DM Sans
// text, pill buttons, card corner, plain words, visible focus, 600px
// one-column phone layout. Tokens copied from design.eknath.dev/llms.txt.
const statusHTML = `<!doctype html>
<html lang="en" data-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>NoCodeREST Lite · Status</title>
<style>
:root{color-scheme:light;--ek-bg:#f5f7fa;--ek-panel:#ffffff;--ek-text:#172033;--ek-muted:#616a7f;--ek-accent:#315efb;--ek-button-fill:#315efb;--ek-button-text:#ffffff;--ek-border:#dde3ec;--ek-ok:#2d6a3f;--ek-radius-card:12px;--ek-radius-pill:999px;--ek-space-2:8px;--ek-space-3:12px;--ek-space-5:24px;--ek-fs-body:15px;--ek-fs-h2:24px;--ek-lh-body:1.7;--ek-font-body:"DM Sans",-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;--ek-font-display:Manrope,"DM Sans",sans-serif}
:root[data-theme=dark]{color-scheme:dark;--ek-bg:#0d1422;--ek-panel:#151f30;--ek-text:#edf2fa;--ek-muted:#a5b2c7;--ek-accent:#9db8ff;--ek-button-fill:#3b5cdb;--ek-border:#2c3a50;--ek-ok:#4fd1a5}
body{margin:0;background:var(--ek-bg);color:var(--ek-text);font-family:var(--ek-font-body);font-size:var(--ek-fs-body);line-height:var(--ek-lh-body)}
main{max-width:640px;margin:0 auto;padding:var(--ek-space-5)}
.card{background:var(--ek-panel);border:1px solid var(--ek-border);border-radius:var(--ek-radius-card);padding:var(--ek-space-5)}
h1{font-family:var(--ek-font-display);font-size:var(--ek-fs-h2);margin:0 0 var(--ek-space-2)}
p{color:var(--ek-muted);margin:0 0 var(--ek-space-3)}
.ok{color:var(--ek-ok);font-weight:600}
a{color:var(--ek-accent)}
a:focus-visible{outline:2px solid var(--ek-accent);outline-offset:2px}
.btn{display:inline-block;background:var(--ek-button-fill);color:var(--ek-button-text);border-radius:var(--ek-radius-pill);padding:var(--ek-space-2) var(--ek-space-5);text-decoration:none;min-height:24px}
@media (max-width:600px){main{padding:var(--ek-space-3)}}
</style>
</head>
<body>
<main><section class="card">
<h1>NoCodeREST Lite</h1>
<p><span class="ok">Running.</span> Webhooks in, cron jobs, and every event recorded. This page shows no data; use the API with a scoped key.</p>
<p><a class="btn" href="/healthz">Check health</a></p>
<p><a href="/api/v1/openapi.json">Read the API description</a></p>
</section></main>
</body>
</html>`

func (p *Platform) statusPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(statusHTML))
}
