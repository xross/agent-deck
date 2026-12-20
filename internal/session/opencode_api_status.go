package session

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// openCodeAPIPollTimeout bounds one status poll of the local OpenCode 2
// service. A miss falls through to the event stream and the pane.
const openCodeAPIPollTimeout = 800 * time.Millisecond

// openCodeAPIStatusTTL is how long a poll result is reused. A status sweep
// is every couple of seconds; asking the service on every sweep would block
// that pass on two local GETs per OpenCode 2 session.
const openCodeAPIStatusTTL = 5 * time.Second

var openCodeAPIPollClient = newOpenCodeServiceClient(openCodeAPIPollTimeout)

// A pass shares immutable service-wide lists. Each instance only retains
// the two answers for its bound id between sweeps.
type openCodeAPISnapshot struct {
	at          time.Time
	turns, jobs map[string]bool
	// shellJobs holds, per session, the shell ids of its running shell
	// jobs; jobs then counts only the jobs that cannot be checked that way.
	// A shell job is confirmed per session (openCodeShellJobLive).
	shellJobs map[string][]string
	svc       openCodeService
}

type openCodeAPIResult struct {
	at        time.Time
	turn, job bool
}

type openCodeAPIStatusMemo struct {
	mu        sync.Mutex
	sessionID string
	result    openCodeAPIResult
}

func (i *Instance) openCodeAPIStatus(pass *StatusUpdatePass, sessionID string) openCodeAPIResult {
	if cfg := pass.UserConfig(); cfg != nil && cfg.OpenCode.DisableSSEStatus {
		return openCodeAPIResult{}
	}
	if !i.openCodeRejectsV1LaunchFlags() {
		return openCodeAPIResult{}
	}

	m := &i.openCodeAPIMemo
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessionID == sessionID && time.Since(m.result.at) < openCodeAPIStatusTTL {
		return m.result
	}
	snapshot := openCodeAPISnapshot{at: time.Now()}
	if binary, ok := i.openCodeLaunchBinary(); ok {
		snapshot = pass.openCodeSnapshot(binary)
	}
	job := snapshot.jobs[sessionID]
	if !job && len(snapshot.shellJobs[sessionID]) > 0 {
		job = openCodeShellJobLive(snapshot.svc, sessionID, snapshot.shellJobs[sessionID])
	}
	m.sessionID = sessionID
	m.result = openCodeAPIResult{at: snapshot.at, turn: snapshot.turns[sessionID], job: job}
	return m.result
}

// Service discovery runs the resolved executable with the process environment
// and working directory. Share only within a pass and never hold the pass
// lock while running the CLI or waiting for the two HTTP requests.
func (p *StatusUpdatePass) openCodeSnapshot(binary string) openCodeAPISnapshot {
	if p == nil {
		return openCodeAPIQuery(binary)
	}
	p.mu.Lock()
	if p.openCodePolls == nil {
		p.openCodePolls = make(map[string]func() openCodeAPISnapshot)
	}
	poll := p.openCodePolls[binary]
	if poll == nil {
		poll = sync.OnceValue(func() openCodeAPISnapshot { return openCodeAPIQuery(binary) })
		p.openCodePolls[binary] = poll
	}
	p.mu.Unlock()
	return poll()
}

// refreshOpenCodeBindingLocked is the pane path's OpenCode session-id refresh.
// The running-job branch returns before that path, so a long job would
// otherwise keep a stale bound id. Caller holds i.mu. The lookup runs outside
// the lock, the same way the metadata block does.
func (i *Instance) refreshOpenCodeBindingLocked(syncMetadata bool) {
	if !syncMetadata || i == nil || i.Tool != "opencode" {
		return
	}
	const interval = 2 * time.Second
	if !i.lastSessionMetaSync.IsZero() && time.Since(i.lastSessionMetaSync) < interval {
		return
	}
	i.lastSessionMetaSync = time.Now()
	i.mu.Unlock()
	i.UpdateOpenCodeSession()
	i.mu.Lock()
}

func openCodeAPIQuery(binary string) openCodeAPISnapshot {
	svc, err := resolveOpenCodeServiceForBinary(binary)
	if err != nil {
		sessionLog.Debug("opencode_api_status_unavailable", slog.String("error", err.Error()))
		return openCodeAPISnapshot{at: time.Now()}
	}
	// Timestamp the request, not the response. Waiting can arrive while
	// the service is returning a list that still includes the old turn.
	snapshot := openCodeAPISnapshot{at: time.Now(), svc: svc}
	ctx, cancel := context.WithTimeout(context.Background(), openCodeAPIPollTimeout)
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() { snapshot.turns = openCodeAPIActive(ctx, svc) })
	wg.Go(func() { snapshot.jobs, snapshot.shellJobs = openCodeAPIJobs(ctx, svc) })
	wg.Wait()
	return snapshot
}

func openCodeAPIActive(ctx context.Context, svc openCodeService) map[string]bool {
	var body struct {
		Data map[string]struct {
			Type string `json:"type"`
		} `json:"data"`
	}
	if !openCodeAPIGet(ctx, svc, "/api/session/active", &body) {
		return nil
	}
	active := make(map[string]bool, len(body.Data))
	for id, st := range body.Data {
		if st.Type == "running" {
			active[id] = true
		}
	}
	return active
}

// openCodeAPIJobs lists the service's running background jobs per session:
// shell jobs with a shell id in shellJobs, every other running job in jobs.
func openCodeAPIJobs(ctx context.Context, svc openCodeService) (jobs map[string]bool, shellJobs map[string][]string) {
	var body struct {
		Data []struct {
			Kind      string `json:"kind"`
			ID        string `json:"id"`
			ShellID   string `json:"shellID"`
			SessionID string `json:"sessionID"`
			Status    string `json:"status"`
		} `json:"data"`
	}
	if !openCodeAPIGet(ctx, svc, "/api/experimental/job", &body) {
		return nil, nil
	}
	jobs = make(map[string]bool)
	shellJobs = make(map[string][]string)
	for _, job := range body.Data {
		if job.SessionID == "" || job.Status != "running" {
			continue
		}
		shellID := job.ShellID
		if shellID == "" && strings.HasPrefix(job.ID, "sh_") {
			shellID = job.ID
		}
		if job.Kind == "shell" && shellID != "" {
			shellJobs[job.SessionID] = append(shellJobs[job.SessionID], shellID)
			continue
		}
		jobs[job.SessionID] = true
	}
	return jobs, shellJobs
}

func openCodeAPIGet(ctx context.Context, svc openCodeService, path string, dest any) bool {
	return openCodeAPIGetStatus(ctx, svc, path, dest) == http.StatusOK
}

// openCodeAPIGetStatus is openCodeAPIGet returning the HTTP status: 200 only
// when dest was filled, 0 when the request or the body failed.
func openCodeAPIGetStatus(ctx context.Context, svc openCodeService, path string, dest any) int {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, svc.URL+path, nil)
	if err != nil {
		return 0
	}
	if svc.Password != "" {
		req.SetBasicAuth("opencode", svc.Password)
	}
	resp, err := openCodeAPIPollClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode
	}
	// Read one byte past the limit so a valid JSON prefix cannot hide
	// an oversized response, even when the service uses chunked encoding.
	body, err := io.ReadAll(io.LimitReader(resp.Body, openCodeSessionResponseLimit+1))
	if err != nil || len(body) > openCodeSessionResponseLimit {
		return 0
	}
	if json.Unmarshal(body, dest) != nil {
		return 0
	}
	return http.StatusOK
}

// OpenCode 2.4.4 can keep a background shell job "running" in its job list
// after the shell itself is gone: its shell registry no longer knows the id
// and no process runs, yet the job never ends, so the session stayed green
// for hours. A running shell job therefore counts only while the service
// still has the shell. A lookup that fails any other way keeps the job, as
// does a job whose session location cannot be read.

// openCodeShellJobLive reports whether any of sessionID's running shell jobs
// still has its shell in the service.
func openCodeShellJobLive(svc openCodeService, sessionID string, shellIDs []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), openCodeAPIPollTimeout)
	defer cancel()
	// Shells are listed per location: ask in the session's own directory.
	var session struct {
		Data struct {
			Location struct {
				Directory string `json:"directory"`
			} `json:"location"`
		} `json:"data"`
	}
	if !openCodeAPIGet(ctx, svc, "/api/session/"+url.PathEscape(sessionID), &session) || session.Data.Location.Directory == "" {
		return true
	}
	query := "?" + url.Values{"location[directory]": {session.Data.Location.Directory}}.Encode()
	for _, id := range shellIDs {
		var shell struct {
			Data struct {
				Status string `json:"status"`
			} `json:"data"`
		}
		switch openCodeAPIGetStatus(ctx, svc, "/api/shell/"+url.PathEscape(id)+query, &shell) {
		case http.StatusOK:
			if shell.Data.Status == "" || shell.Data.Status == "running" {
				return true
			}
		case http.StatusNotFound:
		default:
			return true
		}
	}
	sessionLog.Debug("opencode_job_shell_gone",
		slog.String("opencode_session", sessionID), slog.Int("jobs", len(shellIDs)))
	return false
}
