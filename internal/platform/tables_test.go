package platform

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
)

// people stands in for Firebase: the token is the person's id.
type people struct{}

func (people) Verify(token string) (string, error) {
	if token == "forged" {
		return "", errors.New("bad signature")
	}
	return token, nil
}

type as func(headers ...string) (string, string)

func send(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func field(rec *httptest.ResponseRecorder, name string) any {
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Data[name]
}

const tableAdmin = "/api/v1/projects/tools/tables"

// posts publishes a table with a few fields and returns the platform.
func posts(t *testing.T) (*Platform, map[string]string, func(int, string, string, string, map[string]string) *httptest.ResponseRecorder) {
	t.Helper()
	p, key, admin := owner(t)
	p.NewVerifier = func(string) auth.Verifier { return people{} }
	admin(200, "PATCH", "/api/v1/settings", `{"firebase_project":"my-sites","allowed_sites":["example.com","*.example.com","http://localhost:3000"]}`)
	admin(201, "POST", tableAdmin, `{"name":"posts"}`)
	admin(200, "PATCH", tableAdmin+"/posts", `{"fields":[
		{"name":"title","type":"text","required":true,"searchable":true,"sortable":true,"max_length":20},
		{"name":"slug","type":"text","unique":true,"filterable":true},
		{"name":"views","type":"integer","default":0,"filterable":true,"sortable":true},
		{"name":"price","type":"decimal","sortable":true},
		{"name":"state","type":"choice","choices":["draft","live"],"default":"draft","filterable":true}]}`)
	admin(201, "POST", tableAdmin+"/posts/publish", "")
	h := p.Handler()
	me := map[string]string{"X-API-Key": key}
	return p, me, func(want int, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		rec := send(h, method, path, body, headers)
		if rec.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		return rec
	}
}

func TestRecords(t *testing.T) {
	_, me, do := posts(t)
	const at = "/api/v1/tools/posts"
	rec := do(201, "POST", at, `{"title":"Hello","slug":"hello","price":"12.50"}`, me)
	id := field(rec, "id").(string)
	if field(rec, "views").(float64) != 0 || field(rec, "state") != "draft" {
		t.Fatalf("defaults: %s", rec.Body)
	}
	for body, why := range map[string]string{
		`{}`: "title", `{"title":"x","nope":1}`: "nope", `{"title":"x","views":1.5}`: "views",
		`{"title":"x","price":12.5}`: "price", `{"title":"x","state":"gone"}`: "state",
		`{"title":"a title that is far too long"}`: "title", `{"title":"x","id":"mine"}`: "id",
	} {
		if rec := do(422, "POST", at, body, me); !strings.Contains(rec.Body.String(), why) {
			t.Fatalf("%s should name %s: %s", body, why, rec.Body)
		}
	}
	do(409, "POST", at, `{"title":"Other","slug":"hello"}`, me)
	with := map[string]string{"X-API-Key": me["X-API-Key"], "Idempotency-Key": "once"}
	first := field(do(201, "POST", at, `{"title":"Two","slug":"two","price":"100"}`, with), "id")
	if field(do(200, "POST", at, `{"title":"Two","slug":"two","price":"100"}`, with), "id") != first {
		t.Fatal("the same request made a second record")
	}
	do(409, "POST", at, `{"title":"Changed"}`, with)

	list := func(query string) string { return do(200, "GET", at+query, "", me).Body.String() }
	if s := list("?filter.slug=two"); !strings.Contains(s, `"Two"`) || strings.Contains(s, `"Hello"`) {
		t.Fatalf("filter: %s", s)
	}
	if s := list("?search=ell"); !strings.Contains(s, `"Hello"`) || strings.Contains(s, `"Two"`) {
		t.Fatalf("search: %s", s)
	}
	if s := list("?search=%25"); strings.Contains(s, `"Two"`) {
		t.Fatalf("a %% in a search is a letter, not a wildcard: %s", s)
	}
	if s := list("?sort=price"); strings.Index(s, `"Hello"`) > strings.Index(s, `"Two"`) {
		t.Fatalf("12.50 sorts before 100: %s", s)
	}
	page := do(200, "GET", at+"?page_size=1", "", me)
	var out struct{ Page pageInfo }
	_ = json.Unmarshal(page.Body.Bytes(), &out)
	if s := list("?page_size=1&cursor=" + out.Page.NextCursor); !strings.Contains(s, `"Hello"`) {
		t.Fatalf("second page: %s", s)
	}
	do(400, "GET", at+"?page_size=1&search=x&cursor="+out.Page.NextCursor, "", me)
	do(400, "GET", at+"?filter.title=Hello", "", me) // not declared filterable
	do(400, "GET", at+"?sort=slug", "", me)
	do(400, "GET", at+"?bogus=1", "", me)
	do(422, "GET", at+"?filter.views=many", "", me)
	do(200, "GET", at+"?filter.views=0&filter.state=draft", "", me)

	matched := map[string]string{"X-API-Key": me["X-API-Key"], "If-Match": `"r1"`}
	rec = do(200, "PATCH", at+"/"+id, `{"views":5,"price":null}`, matched)
	if field(rec, "revision").(float64) != 2 || field(rec, "price") != nil || field(rec, "title") != "Hello" {
		t.Fatalf("patch: %s", rec.Body)
	}
	do(412, "PATCH", at+"/"+id, `{"views":6}`, matched)
	do(412, "DELETE", at+"/"+id, "", matched)
	do(422, "PATCH", at+"/"+id, `{"title":null}`, me)
	do(409, "PATCH", at+"/"+id, `{"slug":"two"}`, me)
	do(204, "DELETE", at+"/"+id, "", me)
	do(404, "GET", at+"/"+id, "", me)
	do(404, "GET", "/api/v2/tools/posts", "", me)
}

func TestWhoCanReachATable(t *testing.T) {
	_, me, do := posts(t)
	const at, admin = "/api/v1/tools/posts", tableAdmin + "/posts"
	alice := map[string]string{"Authorization": "Bearer alice"}
	bob := map[string]string{"Authorization": "Bearer bob"}
	anyone := map[string]string{}
	forged := map[string]string{"Authorization": "Bearer forged"}
	keyFor := func(project, scopes string) map[string]string {
		rec := do(201, "POST", "/api/v1/projects/"+project+"/keys", `{"name":"k`+project[:1]+`","scopes":[`+scopes+`]}`, me)
		return map[string]string{"X-API-Key": field(rec, "key").(string)}
	}
	do(201, "POST", "/api/v1/projects", `{"name":"other"}`, me)
	reader, stranger := keyFor("tools", `"data.read"`), keyFor("other", `"data.read","data.write"`)
	seeded := field(do(201, "POST", at, `{"title":"by key","slug":"k"}`, me), "id").(string)

	// Private: the owner and the project's keys only.
	do(401, "GET", at, "", anyone)
	do(401, "GET", at, "", forged)
	do(403, "GET", at, "", alice)
	do(200, "GET", at, "", reader)
	do(403, "POST", at, `{"title":"x"}`, reader)
	do(403, "GET", at, "", stranger)
	do(403, "GET", "/api/v1/tools/nothing", "", alice)
	do(401, "GET", "/api/v1/tools/nothing", "", anyone)
	do(404, "GET", "/api/v1/tools/nothing", "", me)

	// Personal: each person sees and changes only their own rows.
	do(200, "PATCH", admin, `{"access":"personal"}`, me)
	mine := field(do(201, "POST", at, `{"title":"alice's"}`, alice), "id").(string)
	for _, who := range []map[string]string{bob} {
		do(404, "GET", at+"/"+mine, "", who)
		do(404, "PATCH", at+"/"+mine, `{"title":"stolen"}`, who)
		do(404, "DELETE", at+"/"+mine, "", who)
		if s := do(200, "GET", at, "", who).Body.String(); strings.Contains(s, "alice") || strings.Contains(s, "by key") {
			t.Fatalf("bob sees others' rows: %s", s)
		}
	}
	if s := do(200, "GET", at, "", alice).Body.String(); strings.Contains(s, "by key") {
		t.Fatalf("alice sees rows that are not hers: %s", s)
	}
	do(404, "GET", at+"/"+seeded, "", alice)
	do(200, "GET", at+"/"+mine, "", me)
	do(422, "POST", at, `{"title":"x","owner":"bob"}`, alice) // the token says who, not the body
	same := func(who map[string]string) map[string]string {
		return map[string]string{"Authorization": who["Authorization"], "Idempotency-Key": "k1"}
	}
	a := field(do(201, "POST", at, `{"title":"same"}`, same(alice)), "id")
	if b := field(do(201, "POST", at, `{"title":"same"}`, same(bob)), "id"); a == b {
		t.Fatal("one person's idempotency key returned another's record")
	}
	do(401, "GET", at, "", anyone)
	// Signing in gives no hold over the server itself.
	for _, path := range []string{"/api/v1/projects", "/api/v1/events", "/api/v1/projects/tools/store", "/api/v1/system", "/api/v1/projects/tools/openapi.json"} {
		do(403, "GET", path, "", alice)
	}

	// Public: anyone reads; only the owner and keys write.
	do(200, "PATCH", admin, `{"access":"public"}`, me)
	do(200, "GET", at, "", anyone)
	do(200, "GET", at+"/"+seeded, "", anyone)
	do(200, "GET", at, "", alice)
	do(401, "POST", at, `{"title":"x"}`, anyone)
	do(401, "DELETE", at+"/"+seeded, "", anyone)
	do(403, "POST", at, `{"title":"x"}`, alice)
	do(403, "PATCH", at+"/"+mine, `{"title":"x"}`, alice)
	do(401, "GET", "/api/v1/projects/tools/store", "", anyone)
}

func TestVersions(t *testing.T) {
	_, me, do := posts(t)
	const at, admin = "/api/v1/tools/posts", tableAdmin + "/posts"
	do(201, "POST", at, `{"title":"first","slug":"a"}`, me)
	do(201, "POST", at, `{"title":"first","slug":"b"}`, me)
	draft := func(fields string) { do(200, "PATCH", admin, `{"fields":[`+fields+`]}`, me) }
	const base = `{"name":"title","type":"text","required":true},{"name":"slug","type":"text","unique":true}`

	do(409, "POST", admin+"/publish", "", me) // the draft removes nothing yet changes nothing either
	draft(base + `,{"name":"author","type":"text","required":true}`)
	do(409, "POST", admin+"/publish", "", me) // required and no default
	draft(`{"name":"title","type":"integer"},{"name":"slug","type":"text"}`)
	do(409, "POST", admin+"/publish", "", me) // a type cannot change
	draft(`{"name":"title","type":"text","unique":true}`)
	if s := do(409, "POST", admin+"/publish", "", me).Body.String(); !strings.Contains(s, "unique") {
		t.Fatalf("existing duplicates: %s", s)
	}
	draft(base + `,{"name":"author","type":"text","required":true,"default":"me"}`)
	do(201, "POST", admin+"/publish", "", me)

	old := do(201, "POST", at, `{"title":"via v1","slug":"c"}`, me)
	if field(old, "author") != nil {
		t.Fatalf("v1 shows a v2 field: %s", old.Body)
	}
	id := field(old, "id").(string)
	if got := do(200, "GET", "/api/v2/tools/posts/"+id, "", me); field(got, "author") != "me" {
		t.Fatalf("v1 write lacks v2's default: %s", got.Body)
	}
	do(409, "DELETE", admin+"/versions/2", "", me)
	do(204, "DELETE", admin+"/versions/1", "", me)
	do(410, "GET", at, "", me)
	do(200, "GET", "/api/v2/tools/posts", "", me)
	if s := do(200, "GET", "/api/v1/projects/tools/openapi.json", "", me).Body.String(); !strings.Contains(s, "/api/v2/tools/posts") || strings.Contains(s, "/api/v1/tools/posts") {
		t.Fatalf("description: %s", s)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(do(200, "GET", "/api/v1/projects/tools/openapi.json", "", me).Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	all, one := spec.Paths["/api/v2/tools/posts"], spec.Paths["/api/v2/tools/posts/{id}"]
	for what, c := range map[string]struct {
		op          json.RawMessage
		has, hasNot string
	}{
		"create": {all["post"], `"201"`, `"200"`},
		"change": {one["patch"], `"422"`, `"required"`},
		"delete": {one["delete"], `"204"`, `"200"`},
	} {
		if s := string(c.op); !strings.Contains(s, c.has) || strings.Contains(s, c.hasNot) {
			t.Fatalf("%s: %s", what, s)
		}
	}
	do(422, "DELETE", admin, "", me)
	do(204, "DELETE", admin+"?confirm=posts", "", me)
	do(404, "GET", "/api/v2/tools/posts", "", me)
}

func TestAllowedWebsites(t *testing.T) {
	_, me, do := posts(t)
	const at = "/api/v1/tools/posts"
	for origin, allowed := range map[string]bool{
		"https://example.com": true, "https://tools.example.com": true, "http://localhost:3000": true,
		"https://evil-example.com": false, "https://example.com.evil.com": false, "http://example.com": false, "null": false,
	} {
		headers := map[string]string{"Origin": origin, "Access-Control-Request-Method": "GET"}
		rec := do(map[bool]int{true: 204, false: 401}[allowed], "OPTIONS", at, "", headers)
		if got := rec.Header().Get("Access-Control-Allow-Origin") == origin; got != allowed {
			t.Fatalf("%s allowed: %v", origin, got)
		}
	}
	// Browsers get no such permission for the platform's own addresses.
	rec := do(200, "GET", "/api/v1/projects", "", map[string]string{"X-API-Key": me["X-API-Key"], "Origin": "https://example.com"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("management routes are open to other sites")
	}
	do(422, "PATCH", "/api/v1/settings", `{"allowed_sites":["*"]}`, me)
	do(422, "POST", "/api/v1/projects", `{"name":"events"}`, me)
}
