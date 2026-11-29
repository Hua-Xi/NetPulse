package playbook

import "sync"

type Recording struct {
	Active bool     `json:"active"`
	Steps  []string `json:"steps"`
}
type Recorder struct {
	mu    sync.Mutex
	state Recording
}

func (r *Recorder) Set(active bool) Recording {
	r.mu.Lock()
	defer r.mu.Unlock()
	if active && !r.state.Active {
		r.state.Steps = nil
	}
	r.state.Active = active
	return r.copy()
}
func (r *Recorder) View() Recording { r.mu.Lock(); defer r.mu.Unlock(); return r.copy() }
func (r *Recorder) copy() Recording {
	return Recording{r.state.Active, append([]string{}, r.state.Steps...)}
}
func (r *Recorder) Note(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state.Active && titles[s] != "" && len(r.state.Steps) < 12 {
		r.state.Steps = append(r.state.Steps, s)
		if len(r.state.Steps) == 12 {
			r.state.Active = false
		}
	}
}
