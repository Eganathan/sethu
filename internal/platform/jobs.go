package platform

import (
	"net/http"
	"time"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/definitions"
)

type jobView struct {
	ID          string `json:"id"`
	Project     string `json:"project"`
	Schedule    string `json:"schedule"`
	Handler     string `json:"handler"`
	CallbackURL string `json:"callback_url,omitempty"`
	Message     string `json:"message,omitempty"`
	MissedRun   string `json:"missed_run"`
	Paused      bool   `json:"paused"`
	Timezone    string `json:"timezone"`
	Period      string `json:"period,omitempty"`
	Expect      string `json:"expect,omitempty"`
	MaxSeconds  int    `json:"max_seconds,omitempty"`
	Script      string `json:"script,omitempty"`
	SendOutput  bool   `json:"send_output,omitempty"`
	Chat        string `json:"chat,omitempty"`
	NextRunAt   string `json:"next_run_at,omitempty"`
	LastFiredAt string `json:"last_fired_at,omitempty"`
}

func (p *Platform) viewJob(j config.Job) jobView {
	v := jobView{ID: j.ID, Project: j.Project, Schedule: j.Schedule, Handler: j.Handler,
		CallbackURL: j.CallbackURL, Message: j.Message, MissedRun: j.MissedRun, Paused: j.Paused, Timezone: j.Timezone, Period: j.Period, Expect: j.Expect, MaxSeconds: j.MaxSeconds, Script: j.Script, SendOutput: j.SendOutput, Chat: j.Chat}
	if c, err := parseSchedule(j.Schedule, j.Timezone); err == nil && !j.Paused {
		if next := c.Next(time.Now()); !next.IsZero() {
			v.NextRunAt = next.Format(time.RFC3339)
		}
	}
	if t, ok := p.Store.JobLastFired(j.ID); ok {
		v.LastFiredAt = t.Format(time.RFC3339)
	}
	return v
}

// jobViews lists a project's jobs, or every job for "".
func (p *Platform) jobViews(project string) []jobView {
	out := []jobView{}
	for _, j := range p.Defs.Jobs() {
		if project == "" || j.Project == project {
			out = append(out, p.viewJob(j))
		}
	}
	return out
}

func (p *Platform) listJobs(w http.ResponseWriter, r *http.Request) {
	out := p.jobViews(project(r))
	writeJSON(w, 200, envelope{Data: out, Page: &pageInfo{PageSize: len(out)}})
}

func (p *Platform) runJob(w http.ResponseWriter, r *http.Request) {
	job, ok := p.Defs.Job(r.PathValue("id"))
	if !ok || p.outside(r, job.Project) {
		p.fail(w, r, 404, "NOT_FOUND", "No such job.", false)
		return
	}
	id := p.fire(job, "manual")
	if id == "" {
		p.fail(w, r, 500, "SERVER_ERROR", "The job could not be queued.", true)
		return
	}
	writeJSON(w, 202, envelope{Data: map[string]string{"id": id, "status": "pending"}})
}

// runs returns the next n fire times, or nil for a schedule that is wrong or
// never fires.
func runs(schedule, zone string, n int) ([]string, error) {
	c, err := parseSchedule(schedule, zone)
	if err != nil {
		return nil, err
	}
	var out []string
	for t := time.Now(); len(out) < n; {
		if t = c.Next(t); t.IsZero() {
			break
		}
		out = append(out, t.Format(time.RFC3339))
	}
	return out, nil
}

// checkSchedule answers 422 for a schedule that would never run.
func (p *Platform) checkSchedule(w http.ResponseWriter, r *http.Request, schedule, zone string) ([]string, bool) {
	next, err := runs(schedule, zone, 3)
	if err != nil {
		p.fail(w, r, 422, "VALIDATION_FAILED", err.Error(), false)
		return nil, false
	}
	if next == nil {
		p.fail(w, r, 422, "VALIDATION_FAILED", "That schedule never runs.", false)
		return nil, false
	}
	return next, true
}

func (p *Platform) previewCron(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Schedule string  `json:"schedule"`
		Timezone *string `json:"timezone"`
	}
	if !p.decode(w, r, &in, 1024) {
		return
	}
	zone := p.Defs.Settings().Timezone
	if in.Timezone != nil {
		zone = *in.Timezone
	}
	if next, ok := p.checkSchedule(w, r, in.Schedule, zone); ok {
		writeJSON(w, 200, envelope{Data: map[string]any{"next": next}})
	}
}

type jobInput struct {
	ID          string  `json:"id"`
	Schedule    *string `json:"schedule"`
	Handler     *string `json:"handler"`
	CallbackURL *string `json:"callback_url"`
	Message     *string `json:"message"`
	MissedRun   *string `json:"missed_run"`
	Paused      *bool   `json:"paused"`
	Timezone    *string `json:"timezone"`
	Period      *string `json:"period"`
	Expect      *string `json:"expect"`
	MaxSeconds  *int    `json:"max_seconds"`
	Script      *string `json:"script"`
	SendOutput  *bool   `json:"send_output"`
	Chat        *string `json:"chat"`
}

func (in jobInput) apply(j *config.Job) {
	for from, to := range map[*string]*string{in.Schedule: &j.Schedule, in.Handler: &j.Handler,
		in.CallbackURL: &j.CallbackURL, in.MissedRun: &j.MissedRun, in.Message: &j.Message, in.Period: &j.Period, in.Expect: &j.Expect, in.Script: &j.Script, in.Chat: &j.Chat} {
		if from != nil {
			*to = *from
		}
	}
	if in.Paused != nil {
		j.Paused = *in.Paused
	}
	if in.Timezone != nil {
		j.Timezone = *in.Timezone
	}
	if in.MaxSeconds != nil {
		j.MaxSeconds = *in.MaxSeconds
	}
	if in.SendOutput != nil {
		j.SendOutput = *in.SendOutput
	}
}

func (p *Platform) createJob(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := p.Projects.Get(name); !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	var in jobInput
	if !p.decode(w, r, &in, 4096) {
		return
	}
	// A new job takes the server's zone and keeps it, so changing the setting
	// later does not move it.
	j := config.Job{ID: in.ID, Project: name, Handler: "log", MissedRun: "skip", Timezone: p.Defs.Settings().Timezone}
	in.apply(&j)
	p.saveJob(w, r, j, true)
}

func (p *Platform) saveJob(w http.ResponseWriter, r *http.Request, j config.Job, create bool) {
	if !p.scriptKnown(w, r, j.Handler, j.Script) {
		return
	}
	j.Message = clip(j.Message, 1000)
	if _, ok := p.checkSchedule(w, r, j.Schedule, j.Timezone); !ok {
		return
	}
	if create {
		// A name used before must not inherit the old job's last run.
		if _, taken := p.Defs.Job(j.ID); !taken {
			_ = p.Store.ForgetJob(j.ID)
		}
	}
	if err := p.Defs.PutJob(j, create); err != nil {
		p.failed(w, r, err)
		return
	}
	status := 200
	if create {
		status = 201
	}
	writeJSON(w, status, envelope{Data: p.viewJob(j)})
}

// job finds a job of the project in the path.
func (p *Platform) job(w http.ResponseWriter, r *http.Request) (config.Job, bool) {
	j, ok := p.Defs.Job(r.PathValue("job"))
	if !ok || j.Project != r.PathValue("name") {
		p.failed(w, r, definitions.ErrNotFound)
		return j, false
	}
	return j, true
}

func (p *Platform) updateJob(w http.ResponseWriter, r *http.Request) {
	j, ok := p.job(w, r)
	if !ok {
		return
	}
	var in jobInput
	if !p.decode(w, r, &in, 4096) {
		return
	}
	if in.ID != "" && in.ID != j.ID {
		p.fail(w, r, 422, "VALIDATION_FAILED", "A job's name cannot be changed.", false)
		return
	}
	in.apply(&j)
	p.saveJob(w, r, j, false)
}

func (p *Platform) deleteJob(w http.ResponseWriter, r *http.Request) {
	j, ok := p.job(w, r)
	if !ok {
		return
	}
	err := p.Defs.DeleteJob(j.ID)
	if err == nil {
		err = p.Store.ForgetJob(j.ID)
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}
