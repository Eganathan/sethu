package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/definitions"
	"github.com/Eganathan/sethu/internal/projects"
	"github.com/Eganathan/sethu/internal/store"
)

type envelope struct {
	Data any       `json:"data"`
	Page *pageInfo `json:"page,omitempty"`
}
type pageInfo struct {
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
	PageSize   int    `json:"page_size"`
}
type errorBody struct {
	Error struct {
		Code      string            `json:"code"`
		Message   string            `json:"message"`
		Details   map[string]string `json:"details,omitempty"`
		RequestID string            `json:"request_id"`
		Retryable bool              `json:"retryable"`
	} `json:"error"`
}

func (p *Platform) Handler() http.Handler {
	mux := http.NewServeMux()
	p.uiRoutes(mux)
	mux.HandleFunc("GET /healthz", p.health) // no credential, no data
	mux.HandleFunc("POST /hooks/{endpoint}", p.ingest)
	mux.HandleFunc("POST "+commandsPath, p.command)
	mux.HandleFunc("POST "+signInPath, p.signIn)
	mux.HandleFunc("POST /hooks/{endpoint}/{token}", p.ingest)

	mux.HandleFunc("GET /api/v1/events", p.requireScope("events.read", p.listEvents))
	mux.HandleFunc("POST /api/v1/events/{id}/replay", p.requireScope("events.write", p.replay))
	mux.HandleFunc("DELETE /api/v1/events/{id}", p.requireScope("events.write", p.deleteEvent))
	mux.HandleFunc("GET /api/v1/events/{id}", p.requireScope("events.read", p.getEvent))
	mux.HandleFunc("GET /api/v1/jobs", p.requireScope("jobs.read", p.listJobs))
	mux.HandleFunc("POST /api/v1/jobs/{id}/run", p.requireScope("jobs.run", p.runJob))
	mux.HandleFunc("GET /api/v1/metrics", p.requireScope("ops.read", p.metrics))
	mux.HandleFunc("GET /api/v1/me", p.me) // capabilities call
	mux.HandleFunc("POST /api/v1/announce", p.requireScope("announce.send", p.announce))
	mux.HandleFunc("POST /api/v1/ai", p.requireScope("ai.use", p.ai))
	mux.HandleFunc("POST /api/v1/ai/decide", p.requireScope("ai.use", p.decide))
	mux.HandleFunc("POST /api/v1/smriti/mcp", p.requireScope("smriti.read", p.smritiMCP))
	mux.HandleFunc("GET /api/v1/smriti/brief", p.inSmriti("smriti.read", p.smritiBrief))
	mux.HandleFunc("GET /api/v1/smriti/entries", p.inSmriti("smriti.read", p.smritiSearch))
	mux.HandleFunc("POST /api/v1/smriti/entries", p.inSmriti("smriti.write", p.smritiAdd))
	mux.HandleFunc("PATCH /api/v1/smriti/entries/{id}", p.inSmriti("smriti.write", p.smritiChange))
	mux.HandleFunc("PUT /api/v1/smriti/projects/{name}", p.inSmriti("smriti.write", p.smritiProject))
	mux.HandleFunc("DELETE /api/v1/smriti/entries/{id}", p.inSmriti(auth.OwnerScope, p.smritiDelete))
	mux.HandleFunc("GET /api/v1/smriti/export", p.inSmriti(auth.OwnerScope, p.smritiExport))
	mux.HandleFunc("GET /api/v1/projects/{name}/docs", p.projectDocs)
	mux.HandleFunc("GET /api/v1/openapi.json", p.openAPI)

	const item = "/api/v1/projects/{name}/store"
	mux.HandleFunc("GET "+item, p.inProject("store.read", p.listCollections))
	mux.HandleFunc("GET "+item+"/{collection}", p.inProject("store.read", p.listItems))
	mux.HandleFunc("DELETE "+item+"/{collection}", p.inProject("store.write", p.deleteCollection))
	mux.HandleFunc("GET "+item+"/{collection}/{key}", p.inProject("store.read", p.getItem))
	mux.HandleFunc("PUT "+item+"/{collection}/{key}", p.inProject("store.write", p.putItem))
	mux.HandleFunc("DELETE "+item+"/{collection}/{key}", p.inProject("store.write", p.deleteItem))

	const data = "/api/{version}/{project}/{table}"
	mux.HandleFunc("GET "+data, p.listRecords)
	mux.HandleFunc("POST "+data, p.createRecord)
	mux.HandleFunc("GET "+data+"/{id}", p.getRecord)
	mux.HandleFunc("PATCH "+data+"/{id}", p.updateRecord)
	mux.HandleFunc("DELETE "+data+"/{id}", p.deleteRecord)

	p.ownerRoutes(mux)
	return p.withUsage(compress(p.withRequestID(p.blocked(p.apiDomain(p.cors(p.frontDoor(mux)))))))
}

func (p *Platform) ownerRoutes(mux *http.ServeMux) {
	for pattern, handler := range map[string]http.HandlerFunc{
		"GET /api/v1/smriti":                                               p.smritiState,
		"PUT /api/v1/smriti":                                               p.connectSmriti,
		"DELETE /api/v1/smriti":                                            p.removeSmriti,
		"GET /api/v1/announce/templates":                                   p.postTemplates,
		"POST /api/v1/announce/templates":                                  p.savePostTemplate,
		"DELETE /api/v1/announce/templates":                                p.deletePostTemplate,
		"DELETE /api/v1/announce":                                          p.removeAnnouncements,
		"GET /api/v1/announce":                                             p.announcements,
		"GET /api/v1/keys":                                                 p.listSethuKeys,
		"POST /api/v1/keys":                                                p.createSethuKey,
		"DELETE /api/v1/keys/{id}":                                         p.revokeSethuKey,
		"GET /api/v1/projects":                                             p.listProjects,
		"POST /api/v1/projects":                                            p.createProject,
		"GET /api/v1/projects/{name}":                                      p.getProject,
		"PATCH /api/v1/projects/{name}":                                    p.updateProject,
		"DELETE /api/v1/projects/{name}":                                   p.deleteProject,
		"POST /api/v1/projects/{name}/webhooks":                            p.createWebhook,
		"PATCH /api/v1/projects/{name}/webhooks/{hook}":                    p.updateWebhook,
		"DELETE /api/v1/projects/{name}/webhooks/{hook}":                   p.deleteWebhook,
		"POST /api/v1/projects/{name}/webhooks/{hook}/secret":              p.newWebhookSecret,
		"POST /api/v1/projects/{name}/jobs":                                p.createJob,
		"PATCH /api/v1/projects/{name}/jobs/{job}":                         p.updateJob,
		"DELETE /api/v1/projects/{name}/jobs/{job}":                        p.deleteJob,
		"GET /api/v1/projects/{name}/keys":                                 p.listKeys,
		"POST /api/v1/projects/{name}/keys":                                p.createKey,
		"DELETE /api/v1/projects/{name}/keys/{id}":                         p.revokeKey,
		"GET /api/v1/projects/{name}/tables":                               p.listTables,
		"POST /api/v1/projects/{name}/tables":                              p.createTable,
		"GET /api/v1/projects/{name}/tables/{table}":                       p.showTable,
		"PATCH /api/v1/projects/{name}/tables/{table}":                     p.updateTable,
		"DELETE /api/v1/projects/{name}/tables/{table}":                    p.deleteTable,
		"POST /api/v1/projects/{name}/tables/{table}/publish":              p.publishTable,
		"DELETE /api/v1/projects/{name}/tables/{table}/versions/{version}": p.retireVersion,
		"GET /api/v1/projects/{name}/openapi.json":                         p.projectAPI,
		"POST /api/v1/cron/preview":                                        p.previewCron,
		"GET /api/v1/system":                                               p.system,
		"PATCH /api/v1/settings":                                           p.updateSettings,
		"GET /api/v1/backup":                                               p.backup,
		"POST /api/v1/backup/send":                                         p.backupNow,
		"POST /api/v1/telegram/test":                                       p.testTelegram,
		"POST /api/v1/projects/{name}/telegram/test":                       p.testTelegram,
		"POST /api/v1/projects/{name}/preview":                             p.preview,
		"POST /api/v1/projects/{name}/signing-secret":                      p.newSigningSecret,
		"DELETE /api/v1/projects/{name}/signing-secret":                    p.removeSigningSecret,
		"POST /api/v1/telegram/commands":                                   p.enableCommands,
		"DELETE /api/v1/telegram/commands":                                 p.disableCommands,
		"POST /api/v1/telegram/channels":                                   p.telegramChannels,
		"POST /api/v1/telegram/senders":                                    p.telegramSenders,
		"GET /api/v1/scripts":                                              p.listScripts,
		"POST /api/v1/scripts/{script}/run":                                p.testScript,
		"GET /api/v1/scripts/{script}":                                     p.readScript,
		"PUT /api/v1/scripts/{script}":                                     p.writeScript,
		"DELETE /api/v1/scripts/{script}":                                  p.deleteScript,
		"POST /api/v1/owner/2fa":                                           p.turnOnTwoFactor,
		"DELETE /api/v1/owner/2fa":                                         p.turnOffTwoFactor,
		"DELETE /api/v1/owner/session":                                     p.endSession,
		"POST /api/v1/owner/key":                                           p.rotateOwner,
		"DELETE /api/v1/owner/key-file":                                    p.removeKeyFile,
	} {
		mux.HandleFunc(pattern, p.ownerOnly(handler))
	}
}

func (p *Platform) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			id = store.NewID()
		}
		w.Header().Set("X-Request-Id", id) // on every response
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

type ctxKey struct{}

func requestID(r *http.Request) string {
	v, _ := r.Context().Value(ctxKey{}).(string)
	return v
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Platform) fail(w http.ResponseWriter, r *http.Request, status int, code, msg string, retryable bool) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, msg
	b.Error.RequestID, b.Error.Retryable = requestID(r), retryable
	writeJSON(w, status, b)
}

// failed turns an error from the definitions or the store into an answer.
func (p *Platform) failed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, definitions.ErrNotFound), errors.Is(err, store.ErrNotFound), errors.Is(err, projects.ErrNotFound):
		p.fail(w, r, 404, "NOT_FOUND", "Not found.", false)
	case errors.Is(err, definitions.ErrExists), errors.Is(err, projects.ErrExists):
		p.fail(w, r, 409, "NAME_TAKEN", "That name is already used.", false)
	case errors.Is(err, definitions.ErrInvalid), errors.Is(err, projects.ErrName), errors.Is(err, projects.ErrLong), errors.Is(err, projects.ErrReserved), errors.Is(err, projects.ErrChat):
		p.fail(w, r, 422, "VALIDATION_FAILED", err.Error(), false)
	case errors.Is(err, store.ErrQuota):
		p.fail(w, r, 413, "STORE_FULL", "The project's store is full.", false)
	default:
		p.Log.Error("request", "path", r.URL.Path, "err", err)
		p.fail(w, r, 500, "SERVER_ERROR", "That could not be done.", true)
	}
}

// decode reads a small JSON body, refusing fields it does not know.
func (p *Platform) decode(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			p.fail(w, r, 413, "PAYLOAD_TOO_LARGE", "Largest request is 256 KB.", false)
			return false
		}
		p.fail(w, r, 400, "MALFORMED", "Send JSON with the expected fields.", false)
		return false
	}
	return true
}

func (p *Platform) health(w http.ResponseWriter, r *http.Request) {
	if err := p.Store.Ping(); err != nil {
		p.Log.Error("health", "err", err)
		writeJSON(w, 503, envelope{Data: map[string]string{"status": "failing"}})
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]string{"status": "ok"}})
}

// requireScope lets a credential through if it has the scope. The owner, who
// belongs to no project, may do everything.
func (p *Platform) requireScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := principalOf(r)
		if !ok { // the front door refuses these first; fail closed regardless
			p.unauthorized(w, r)
			return
		}
		if !principal.Has(scope) && !(principal.Project == "" && principal.Has(auth.OwnerScope)) {
			p.forbidden(w, r)
			return
		}
		next(w, r)
	}
}

func (p *Platform) forbidden(w http.ResponseWriter, r *http.Request) {
	p.fail(w, r, 403, "FORBIDDEN", "This credential may not do that.", false)
}

// ownerOnly needs the owner scope on a credential tied to no project, so a
// project key cannot be given these by naming the scope.
func (p *Platform) ownerOnly(next http.HandlerFunc) http.HandlerFunc {
	return p.requireScope(auth.OwnerScope, func(w http.ResponseWriter, r *http.Request) {
		if project(r) != "" {
			p.forbidden(w, r)
			return
		}
		next(w, r)
	})
}

// inProject needs the scope, within the project named in the path.
func (p *Platform) inProject(scope string, next http.HandlerFunc) http.HandlerFunc {
	return p.requireScope(scope, func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if p.outside(r, name) {
			p.forbidden(w, r)
			return
		}
		if _, ok := p.Projects.Get(name); !ok {
			p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
			return
		}
		next(w, r)
	})
}

func (p *Platform) allow(name string) bool {
	v, _ := p.limits.LoadOrStore(name, &rateWindow{start: time.Now()})
	return v.(*rateWindow).take(p.ratePerMinute())
}

// project is the one project this request is held to; "" means all of them
// (the owner).
func project(r *http.Request) string {
	pr, _ := principalOf(r)
	return pr.Project
}

// outside reports, and logs, a request for another project's record.
func (p *Platform) outside(r *http.Request, owner string) bool {
	if mine := project(r); mine != "" && mine != owner {
		p.Log.Warn("cross-project request denied", "key_project", mine, "asked", owner, "path", r.URL.Path)
		return true
	}
	return false
}

func (p *Platform) me(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalOf(r)
	if !ok {
		p.unauthorized(w, r)
		return
	}
	writeJSON(w, 200, envelope{Data: principal})
}

// openAPISpec is read from GitHub, so the program does not carry it.
const openAPISpec = "https://raw.githubusercontent.com/Eganathan/sethu/master/docs/openapi.json"

func (p *Platform) openAPI(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, openAPISpec, http.StatusFound)
}
