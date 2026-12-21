package platform

import (
	"strings"
	"testing"
)

func TestProjectDocs(t *testing.T) {
	p, me, do := posts(t)
	key := field(do(201, "POST", "/api/v1/projects/tools/keys", `{"name":"dev","scopes":["data.read"]}`, me), "key").(string)
	do(201, "POST", "/api/v1/projects", `{"name":"other"}`, me)
	stranger := field(do(201, "POST", "/api/v1/projects/other/keys", `{"name":"dev","scopes":["data.read"]}`, me), "key").(string)
	const at = "/api/v1/projects/tools/docs?base=https://api.example.com/ignored/path"
	got := do(200, "GET", at, "", map[string]string{"X-API-Key": key})
	text, _ := field(got, "markdown").(string)
	for _, want := range []string{
		"# tools API", "https://api.example.com/api/v1/tools/posts", "| title | text | required; at most 20 characters | sort, search |",
		"| state | choice | default \"draft\"; one of draft, live | filter |", "filter.slug=text&sort=-title&search=word",
		"/api/v1/projects/tools/store/{collection}/{key}", "https://api.example.com/hooks/github", "daily-check", "VALIDATION_FAILED",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "ignored") {
		t.Fatal("only the server's address is taken from base")
	}
	do(403, "GET", at, "", map[string]string{"X-API-Key": stranger})
	do(401, "GET", at, "", nil)
	if p.Projects == nil {
		t.Fatal("no projects")
	}
}
