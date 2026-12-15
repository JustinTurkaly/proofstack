// Package instance keeps one instance's folder under .envstack: its
// logs, binaries, state and report, and a lock so two envstack commands
// never change the same instance at once.
package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Root is the folder beside the stack file that holds every instance.
const Root = ".envstack"

// Instance is one instance's folder.
type Instance struct {
	Name string
	Dir  string // the stack file's folder
}

// New returns the instance named name for the stack file in dir.
func New(dir, name string) *Instance { return &Instance{Name: name, Dir: dir} }

// Path is the instance's folder.
func (i *Instance) Path(elem ...string) string {
	return filepath.Join(append([]string{i.Dir, Root, i.Name}, elem...)...)
}

// Rel is the same path relative to the stack file's folder, for reports.
func (i *Instance) Rel(elem ...string) string {
	return filepath.ToSlash(filepath.Join(append([]string{Root, i.Name}, elem...)...))
}

// Prepare makes the instance's folders and keeps .envstack out of git.
func (i *Instance) Prepare() error {
	for _, d := range []string{i.Path("logs"), i.Path("bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	ignore := filepath.Join(i.Dir, Root, ".gitignore")
	if _, err := os.Stat(ignore); errors.Is(err, os.ErrNotExist) {
		return os.WriteFile(ignore, []byte("# Written by envstack: everything here is per machine.\n*\n"), 0o644)
	}
	return nil
}

// State is what envstack remembers about a running instance, so a later
// command can stop or describe it.
type State struct {
	Stack    string            `json:"stack"`
	Instance string            `json:"instance"`
	Project  string            `json:"project"` // the Compose project name
	Compose  []string          `json:"compose"` // the compose files it was started with
	Override string            `json:"override,omitempty"`
	Started  time.Time         `json:"started"`
	Docker   bool              `json:"docker_started_by_envstack,omitempty"`
	Deps     []string          `json:"dependencies"` // the compose services up started
	Services []*ServiceState   `json:"services"`
	URLs     map[string]string `json:"urls,omitempty"` // each part's address, secrets masked
	// Ports are the free ports up picked, in the order the plan asked
	// for them, so health and restart resolve the same plan again.
	Ports []int `json:"ports,omitempty"`
	// AutoPorts is up --ports auto: fixed ports were swapped for free
	// ones. Published is the host port Compose gave each dependency's
	// container port, so the next up asks for the same ones again.
	AutoPorts bool                      `json:"auto_ports,omitempty"`
	Published map[string]map[string]int `json:"published,omitempty"`
	// Mocks maps each mock's Compose service to the part it stands in
	// for; Stubs maps each stub listener to the log of what callers sent.
	Mocks map[string]string `json:"mocks,omitempty"`
	Stubs map[string]string `json:"stubs,omitempty"`
	// Driver is how up ran the dependencies: docker (the default when
	// empty) or native. Native holds the processes the native driver
	// started for them, so down stops them even after up was killed.
	Driver       string          `json:"driver,omitempty"`
	DriverReason string          `json:"driver_reason,omitempty"`
	Native       []*ServiceState `json:"native,omitempty"`
}

// ServiceState is one host service.
type ServiceState struct {
	Name  string `json:"name"`
	Pid   int    `json:"pid"`
	Ident string `json:"ident,omitempty"` // the process's start time, so a reused pid isn't mistaken for it
	Log   string `json:"log"`             // relative to the stack file's folder
	URL   string `json:"url,omitempty"`
	// Exit is the file a native process's exit code is written to when
	// it ends, relative to the stack file's folder.
	Exit string `json:"exit,omitempty"`
	// Spec sums up what a native process was started with (command,
	// env, folder, ports), so a later up keeps it only if nothing changed.
	Spec string `json:"spec,omitempty"`
}

// Service returns the named service's state, or nil.
func (s *State) Service(name string) *ServiceState {
	for _, x := range s.Services {
		if x.Name == name {
			return x
		}
	}
	return nil
}

// LoadState reads the instance's state; it returns nil and no error when
// the instance was never started or was taken down.
func (i *Instance) LoadState() (*State, error) {
	b, err := os.ReadFile(i.Path("state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s is damaged (%v); run envstack down --instance %s to start clean", i.Rel("state.json"), err, i.Name)
	}
	return &s, nil
}

// SaveState writes the state, replacing the file in one step.
func (i *Instance) SaveState(s *State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(i.Path("state.json"), append(b, '\n'), 0o644)
}

// ClearState forgets the instance after down.
func (i *Instance) ClearState() error {
	err := os.Remove(i.Path("state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// WriteFile writes a file in the instance's folder in one step, with
// mode from the start (a temporary file is renamed into place).
func (i *Instance) WriteFile(name string, b []byte, mode os.FileMode) error {
	return writeFile(i.Path(name), b, mode)
}

// Remove deletes a file in the instance's folder; a missing file is fine.
func (i *Instance) Remove(name string) error {
	if err := os.Remove(i.Path(name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func writeFile(path string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	_ = os.Remove(tmp) // OpenFile keeps an old file's mode
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil { // the umask may have narrowed or not; set it exactly
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// LockedError is another envstack command holding the instance.
type LockedError struct {
	Instance string
	Holder   string // what the lock file says holds it: pid and command
}

func (e *LockedError) Error() string {
	if e.Holder != "" {
		return "another envstack command is changing instance " + e.Instance + ": " + e.Holder
	}
	return "another envstack command is changing instance " + e.Instance
}

// Lock takes the instance's lock, waiting up to wait for another command
// to finish, and writes holder (such as "pid 4242, envstack up") into the
// lock file so a refused command can name it. Call the returned function
// to let go.
func (i *Instance) Lock(wait time.Duration, holder string) (func(), error) {
	if err := os.MkdirAll(i.Path(), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(i.Path("lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		ok, err := tryLock(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		if ok {
			if err := f.Truncate(0); err == nil {
				_, _ = f.WriteAt([]byte(holder+"\n"), 0)
			}
			return func() { _ = f.Truncate(0); unlock(f); f.Close() }, nil
		}
		if time.Now().After(deadline) {
			b, _ := os.ReadFile(i.Path("lock"))
			f.Close()
			return nil, &LockedError{Instance: i.Name, Holder: strings.TrimSpace(string(b))}
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// List names the instances that have a saved state under dir's
// .envstack folder, sorted.
func List(dir string) ([]string, error) {
	es, err := os.ReadDir(filepath.Join(dir, Root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range es {
		if e.IsDir() {
			if _, err := os.Stat(filepath.Join(dir, Root, e.Name(), "state.json")); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	sort.Strings(out)
	return out, nil
}
