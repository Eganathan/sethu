package platform

import (
	"net/http"

	"github.com/Eganathan/sethu/internal/auth"
)

func (p *Platform) listProjects(w http.ResponseWriter, r *http.Request) {
	list := p.Projects.List()
	writeJSON(w, 200, envelope{Data: list, Page: &pageInfo{PageSize: len(list)}})
}

func (p *Platform) createProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !p.decode(w, r, &in, 4096) {
		return
	}
	created, err := p.Projects.Create(in.Name, in.Description)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 201, envelope{Data: created})
}

func (p *Platform) getProject(w http.ResponseWriter, r *http.Request) {
	prj, ok := p.Projects.Get(r.PathValue("name"))
	if !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	counts, err := p.Store.Counts(prj.Name)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]any{
		"project": prj, "signing": p.Defs.Secret(signingName(prj.Name)) != "", "webhooks": p.webhookViews(prj.Name), "jobs": p.jobViews(prj.Name), "events": counts,
	}})
}

func (p *Platform) updateProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Description  *string `json:"description"`
		TelegramChat *string `json:"telegram_chat"`
	}
	if !p.decode(w, r, &in, 4096) {
		return
	}
	current, ok := p.Projects.Get(r.PathValue("name"))
	if !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	set(&current.Description, in.Description)
	set(&current.TelegramChat, in.TelegramChat)
	updated, err := p.Projects.Update(current.Name, current.Description, current.TelegramChat)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: updated})
}

// deleteProject removes a project and everything in it. Naming it again in
// the address guards against deleting by accident.
func (p *Platform) deleteProject(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := p.Projects.Get(name); !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	if r.URL.Query().Get("confirm") != name {
		p.fail(w, r, 422, "CONFIRM_REQUIRED", "Add ?confirm= with the project's name to delete it.", false)
		return
	}
	// Definitions first, so nothing new arrives while the data is removed.
	jobs := p.jobViews(name)
	for _, t := range p.Defs.Tables(name) {
		if err := p.Store.SetIndexes(name, t.Name, nil); err != nil {
			p.failed(w, r, err)
			return
		}
	}
	err := p.Defs.DeleteProject(name)
	if err == nil {
		err = p.Defs.SetNamedSecret(signingName(name), "")
	}
	if err == nil {
		err = p.Store.DeleteProject(name)
	}
	for _, j := range jobs {
		if err == nil {
			err = p.Store.ForgetJob(j.ID)
		}
	}
	if err == nil {
		err = p.Projects.Delete(name)
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

func (p *Platform) rotateOwner(w http.ResponseWriter, r *http.Request) {
	plain, err := auth.RotateOwner(p.Store)
	if err == nil {
		// Every other session ends with the old key.
		err = p.Store.RevokeOthers(auth.SessionName, "", auth.HashKey(r.Header.Get("X-API-Key")))
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, envelope{Data: map[string]string{"key": plain}})
}
