package platform

import (
	"encoding/json"
	"fmt"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"

	"github.com/Eganathan/sethu/internal/tables"
)

// A project's API reference, written from what the project actually has, so
// nobody has to guess an address or a field. The UI shows the sections; the
// same content is offered as Markdown.

type docBlock struct {
	Text  string     `json:"text,omitempty"`
	Code  string     `json:"code,omitempty"`
	Table [][]string `json:"table,omitempty"` // the first row heads it
}

type docSection struct {
	Title  string     `json:"title"`
	Blocks []docBlock `json:"blocks"`
}

func itoa(n int) string { return strconv.Itoa(n) }

func text(format string, args ...any) docBlock { return docBlock{Text: fmt.Sprintf(format, args...)} }
func code(format string, args ...any) docBlock { return docBlock{Code: fmt.Sprintf(format, args...)} }

func markdown(title string, sections []docSection) string {
	var b strings.Builder
	cell := func(s string) string { return strings.ReplaceAll(s, "|", "\\|") }
	fmt.Fprintf(&b, "# %s\n", title)
	for _, s := range sections {
		fmt.Fprintf(&b, "\n## %s\n", s.Title)
		for _, x := range s.Blocks {
			switch {
			case x.Code != "":
				fmt.Fprintf(&b, "\n```\n%s\n```\n", x.Code)
			case len(x.Table) > 0:
				b.WriteString("\n")
				for i, row := range x.Table {
					for _, c := range row {
						b.WriteString("| " + cell(c) + " ")
					}
					b.WriteString("|\n")
					if i == 0 {
						b.WriteString(strings.Repeat("|---", len(row)) + "|\n")
					}
				}
			default:
				fmt.Fprintf(&b, "\n%s\n", x.Text)
			}
		}
	}
	return b.String()
}

// example is a value of the field's type, for sample requests.
func example(f tables.Field) any {
	switch f.Type {
	case "integer":
		return 1
	case "boolean":
		return true
	case "decimal":
		return "12.50"
	case "date":
		return "2026-01-31"
	case "datetime":
		return "2026-01-31T09:30:00Z"
	case "email":
		return "ada@example.com"
	case "choice":
		if len(f.Choices) > 0 {
			return f.Choices[0]
		}
	case "json":
		return map[string]any{}
	}
	return "text"
}

func fieldRows(fields []tables.Field) [][]string {
	rows := [][]string{{"Field", "Type", "Rules", "You can"}}
	for _, f := range fields {
		rules, can := []string{}, []string{}
		if f.Required {
			rules = append(rules, "required")
		}
		if f.Unique {
			rules = append(rules, "unique")
		}
		if f.Default != nil {
			rules = append(rules, "default "+string(f.Default))
		}
		if len(f.Choices) > 0 {
			rules = append(rules, "one of "+strings.Join(f.Choices, ", "))
		}
		if f.Type == "text" && f.MaxLength > 0 {
			rules = append(rules, fmt.Sprintf("at most %d characters", f.MaxLength))
		}
		if f.Type == "decimal" {
			rules = append(rules, `sent as text, such as "12.50"`)
		}
		if f.Filterable {
			can = append(can, "filter")
		}
		if f.Sortable {
			can = append(can, "sort")
		}
		if f.Searchable {
			can = append(can, "search")
		}
		rows = append(rows, []string{f.Name, f.Type, strings.Join(rules, "; "), strings.Join(can, ", ")})
	}
	return rows
}

var accessWords = map[string]string{
	tables.Private:  "Private: needs the owner key, or a project key with data.read or data.write.",
	tables.Personal: "Personal: a signed-in person (Firebase ID token) reads and writes their own rows. Project keys see all rows.",
	tables.Public:   "Public: anyone may read, with no credential. Writing needs a key with data.write.",
	tables.Shared:   "Shared: any signed-in person (Firebase ID token) reads every row. Writing needs a key with data.write.",
}

func noKeyWords(t tables.Table) string {
	if t.NoKeys {
		return " Project keys are refused on this table: the key examples below do not apply."
	}
	return ""
}

func tableSection(at addresses, t tables.Table) docSection {
	v, published := t.Latest()
	s := docSection{Title: "Table: " + t.Name}
	if t.Description != "" {
		s.Blocks = append(s.Blocks, text("%s", t.Description))
	}
	if !published {
		s.Blocks = append(s.Blocks, text("Not published yet, so it has no address."))
		return s
	}
	url := at.table(t.Project, t.Name, v.Version)
	body := map[string]any{}
	record := map[string]any{"id": "9f2c41…", "created_at": "2026-01-31T09:30:00Z", "updated_at": "2026-01-31T09:30:00Z", "revision": 1}
	filter, sort, search := "", "", false
	for _, f := range v.Fields {
		body[f.Name], record[f.Name] = example(f), example(f)
		if f.Filterable && filter == "" {
			filter = fmt.Sprintf("filter.%s=%s", f.Name, neturl.QueryEscape(fmt.Sprint(example(f))))
		}
		if f.Sortable && sort == "" {
			sort = "sort=-" + f.Name
		}
		search = search || f.Searchable
	}
	query := []string{}
	for _, q := range []string{filter, sort} {
		if q != "" {
			query = append(query, q)
		}
	}
	if search {
		query = append(query, "search=word")
	}
	query = append(query, "page_size=20")
	in, _ := json.Marshal(body)
	out, _ := json.MarshalIndent(map[string]any{"data": record}, "", "  ")
	s.Blocks = append(s.Blocks,
		text("Version %d. %s", v.Version, accessWords[t.Access]+noKeyWords(t)),
		docBlock{Table: fieldRows(v.Fields)},
		text("Every row also has id, created_at, updated_at and revision; Sethu sets them."),
		docBlock{Table: [][]string{{"Method", "Address", "Does"},
			{"GET", url, "list, newest first"}, {"POST", url, "create one"},
			{"GET", url + "/{id}", "read one"}, {"PATCH", url + "/{id}", "change the fields sent; null clears one"},
			{"DELETE", url + "/{id}", "delete one"}}},
		text("Create. Idempotency-Key makes a retry safe: the same key returns the first record."),
		code("curl -X POST %s \\\n  -H \"X-API-Key: $KEY\" -H \"Idempotency-Key: once-1\" \\\n  -d '%s'", url, strings.ReplaceAll(string(in), "'", `'\''`)),
		text("Answer, 201:"), code("%s", out),
		text("List. Filtering, sorting and search work only on the fields marked above. Pass page.next_cursor back as cursor for more."),
		code("curl \"%s?%s\" \\\n  -H \"X-API-Key: $KEY\"", url, strings.Join(query, "&")),
		code("{\n  \"data\": [ … ],\n  \"page\": { \"next_cursor\": \"…\", \"has_more\": true, \"page_size\": 20 }\n}"),
		text("Change and delete. If-Match with the revision you read is optional; it refuses the write if the row changed since."),
		code("curl -X PATCH %s/{id} -H \"X-API-Key: $KEY\" -H 'If-Match: \"r1\"' -d '{}'\ncurl -X DELETE %s/{id} -H \"X-API-Key: $KEY\"", url, url))
	if t.Access == tables.Personal || t.Access == tables.Shared {
		s.Blocks = append(s.Blocks, text("From a web app, send the signed-in person's token. Add the site under Allowed websites."),
			code("const token = await auth.currentUser.getIdToken()\nawait fetch('%s', {\n  headers: { Authorization: `Bearer ${token}` },\n})", url))
	}
	return s
}

func (p *Platform) docSections(at addresses, project string) []docSection {
	sections := []docSection{{Title: "Calling the API", Blocks: []docBlock{
		text("Send a project key in the X-API-Key header. Make one on the Keys tab with only the scopes the app needs, and never put it in web or mobile app code."),
		code("export KEY='sethu_…'"),
		text("Bodies are JSON. Success is {\"data\": …}. An error looks like this; branch on the code, not the message."),
		code("{ \"error\": { \"code\": \"VALIDATION_FAILED\", \"message\": \"Some fields are not valid.\",\n    \"details\": { \"title\": \"is required\" }, \"request_id\": \"…\", \"retryable\": false } }"),
		{Table: [][]string{{"Status", "Code", "Means"},
			{"401", "UNAUTHENTICATED", "no key, or a wrong or revoked one"}, {"403", "FORBIDDEN", "the key lacks the scope, or is another project's"},
			{"404", "NOT_FOUND", "no such record, item or address"}, {"409", "DUPLICATE, IDEMPOTENCY_CONFLICT", "a unique value or a reused Idempotency-Key"},
			{"412", "REVISION_MISMATCH", "it changed since you read it"}, {"413", "PAYLOAD_TOO_LARGE, STORE_FULL", "over 256 KB, or the project is full"},
			{"422", "VALIDATION_FAILED", "details names each field"}, {"429", "RATE_LIMITED", fmt.Sprintf("over %d requests a minute; see Retry-After", p.ratePerMinute())}}},
	}}}
	for _, t := range p.Defs.Tables(project) {
		sections = append(sections, tableSection(at, t))
	}
	store := at.store(project)
	sections = append(sections, docSection{Title: "Store", Blocks: []docBlock{
		text("Any JSON under a collection and a key, with an optional expiry in seconds. Needs store.read or store.write."),
		{Table: [][]string{{"Method", "Address", "Does"},
			{"GET", store, "list collections"}, {"GET", store + "/{collection}", "list items; prefix, cursor, page_size"},
			{"PUT", store + "/{collection}/{key}", `write {"value": …, "ttl": seconds}`}, {"GET", store + "/{collection}/{key}", "read"},
			{"DELETE", store + "/{collection}/{key}", "delete"}, {"DELETE", store + "/{collection}", "delete the collection"}}},
		code("curl -X PUT %s/sessions/user-1 -H \"X-API-Key: $KEY\" \\\n  -d '{\"value\":{\"name\":\"Ada\"},\"ttl\":600}'", store),
		code("{ \"data\": { \"key\": \"user-1\", \"value\": { \"name\": \"Ada\" },\n    \"expires_at\": \"2026-01-31T09:40:00Z\", \"updated_at\": \"2026-01-31T09:30:00Z\", \"revision\": 1 } }"),
		text("A key is letters, digits and . _ : @ - (at most 200). A value is at most 256 KB; this project may hold %s.", size(p.quota())),
	}})
	hooks := docSection{Title: "Webhooks"}
	for _, e := range p.Defs.Webhooks() {
		if e.Project != project {
			continue
		}
		url := at.hook(project, e.Name)
		switch e.VerifyMode() {
		case "signature":
			hooks.Blocks = append(hooks.Blocks, text("%s: the sender signs the body with the webhook's secret (HMAC-SHA256), as GitHub does.", e.Name),
				code("body='{\"hello\":\"world\"}'\nsig=$(printf %%s \"$body\" | openssl dgst -sha256 -hmac \"$SECRET\" -r | cut -d' ' -f1)\ncurl -X POST %s -H \"X-Hub-Signature-256: sha256=$sig\" -d \"$body\"", url))
		case "telegram":
			hooks.Blocks = append(hooks.Blocks, text("%s: Telegram sends the secret in X-Telegram-Bot-Api-Secret-Token.", e.Name), code("POST %s", url))
		case "address":
			hooks.Blocks = append(hooks.Blocks, text("%s: the address ends with its secret, shown when it was made.", e.Name), code("POST %s/{secret}", url))
		default:
			hooks.Blocks = append(hooks.Blocks, text("%s: unprotected.", e.Name), code("POST %s", url))
		}
	}
	if len(hooks.Blocks) > 0 {
		hooks.Blocks = append(hooks.Blocks, text("Accepted deliveries answer 202. A repeat with the same Idempotency-Key or X-GitHub-Delivery is not recorded twice."))
		sections = append(sections, hooks)
	}
	jobs := [][]string{{"Job", "Run it now"}}
	for _, j := range p.Defs.Jobs() {
		if j.Project == project {
			jobs = append(jobs, []string{j.ID, "POST " + at.job(project, j.ID)})
		}
	}
	if p.Defs.Secret(signingName(project)) != "" {
		sections = append(sections, docSection{Title: "Events sent to your app", Blocks: []docBlock{
			text("Sethu signs what it sends on with this project's signing secret: %s is sha256= and the HMAC-SHA256 of the body. Check it before trusting the request, and use Idempotency-Key to ignore repeats.", signatureHeader),
			code("import { createHmac, timingSafeEqual } from 'node:crypto'\n\nfunction fromSethu(body, header, secret) {\n  const want = 'sha256=' + createHmac('sha256', secret).update(body).digest('hex')\n  return header?.length === want.length && timingSafeEqual(Buffer.from(header), Buffer.from(want))\n}")}})
	}
	if len(jobs) > 1 {
		sections = append(sections, docSection{Title: "Cron jobs", Blocks: []docBlock{
			text("Jobs run on their schedule by themselves. A key with jobs.run can also start one."), {Table: jobs}}})
	}
	return sections
}

// projectDocs answers for the owner and for any key of the project, so the
// people writing against it can read it.
func (p *Platform) projectDocs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	pr, ok := principalOf(r)
	if !ok || (pr.Project != name && !(pr.Project == "" && pr.Has("owner"))) {
		p.forbidden(w, r)
		return
	}
	if _, found := p.Projects.Get(name); !found {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	base := "https://your-server"
	if u, err := neturl.Parse(r.URL.Query().Get("base")); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		base = u.Scheme + "://" + u.Host
	}
	at := addresses{base: base}
	if domain := p.Defs.Settings().APIDomain; domain != "" {
		at = addresses{base: "https://" + domain, short: true}
	}
	sections := p.docSections(at, name)
	writeJSON(w, 200, envelope{Data: map[string]any{"sections": sections, "markdown": markdown(name+" API", sections)}})
}
