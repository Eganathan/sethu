package platform

import (
	"strings"
	"testing"
)

func TestSharedAndSignInOnlyTables(t *testing.T) {
	_, me, do := posts(t)
	const at, admin = "/api/v1/tools/posts", tableAdmin + "/posts"
	alice := map[string]string{"Authorization": "Bearer alice"}
	key := map[string]string{"X-API-Key": field(do(201, "POST", "/api/v1/projects/tools/keys", `{"name":"app","scopes":["data.read","data.write"]}`, me), "key").(string)}
	id := field(do(201, "POST", at, `{"title":"for members"}`, me), "id").(string)

	// Shared: signed-in people read every row and write none.
	do(200, "PATCH", admin, `{"access":"shared"}`, me)
	if s := do(200, "GET", at, "", alice).Body.String(); !strings.Contains(s, "for members") {
		t.Fatalf("shared read: %s", s)
	}
	do(403, "POST", at, `{"title":"x"}`, alice)
	do(403, "DELETE", at+"/"+id, "", alice)
	do(401, "GET", at, "", nil)
	do(200, "GET", at, "", key)

	// Sign-in only: keys are refused, people and the owner are not.
	do(200, "PATCH", admin, `{"no_keys":true}`, me)
	do(403, "GET", at, "", key)
	do(403, "POST", at, `{"title":"x"}`, key)
	do(200, "GET", at, "", alice)
	do(200, "GET", at, "", me)
	do(200, "PATCH", admin, `{"access":"personal"}`, me)
	do(201, "POST", at, `{"title":"mine"}`, alice)
	do(403, "GET", at, "", key)
	if s := do(200, "GET", "/api/v1/projects/tools/docs", "", me).Body.String(); !strings.Contains(s, "keys are refused") {
		t.Fatal("the docs should say keys are refused")
	}
	do(200, "PATCH", admin, `{"no_keys":false}`, me)
	do(200, "GET", at, "", key)
}
