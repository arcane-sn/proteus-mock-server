package rule

import "sync"

// Runtime holds the in-memory, per-process mock state: rule hit counters
// (for {{seq}} and sequence/cycle responses) and the project state written by
// state_set and read by {{state.<key>}}. It is lost on restart.
type Runtime struct {
	mu    sync.Mutex
	hits  map[string]map[string]int // project -> rule -> hits
	state map[string]map[string]string
}

// NewRuntime returns an empty Runtime.
func NewRuntime() *Runtime {
	return &Runtime{hits: map[string]map[string]int{}, state: map[string]map[string]string{}}
}

// Hit counts one more match of ruleID and returns the new count (first hit is 1).
func (rt *Runtime) Hit(projectID, ruleID string) int {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.hits[projectID] == nil {
		rt.hits[projectID] = map[string]int{}
	}
	rt.hits[projectID][ruleID]++
	return rt.hits[projectID][ruleID]
}

// SetState stores values into the state of projectID.
func (rt *Runtime) SetState(projectID string, values map[string]string) {
	if len(values) == 0 {
		return
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.state[projectID] == nil {
		rt.state[projectID] = map[string]string{}
	}
	for k, v := range values {
		rt.state[projectID][k] = v
	}
}

// State returns a copy of the state of projectID.
func (rt *Runtime) State(projectID string) map[string]string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	out := make(map[string]string, len(rt.state[projectID]))
	for k, v := range rt.state[projectID] {
		out[k] = v
	}
	return out
}

// Hits returns a copy of the hit counters of projectID, by rule id.
func (rt *Runtime) Hits(projectID string) map[string]int {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	out := make(map[string]int, len(rt.hits[projectID]))
	for k, v := range rt.hits[projectID] {
		out[k] = v
	}
	return out
}

// Reset clears the state and hit counters of projectID.
func (rt *Runtime) Reset(projectID string) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	delete(rt.state, projectID)
	delete(rt.hits, projectID)
}
