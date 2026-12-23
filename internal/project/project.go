// Package project keeps the apps being made: their chat, state and builds.
//
// Each project is a folder:
//
//	state.json   everything the server knows
//	app/         the source; the only folder the agent may write to
//	builds/      N.xex or N.atr, and N-src.zip with the source it came from
package project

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

type State byte

// Values are those of docs/protocol.md.
const (
	Idle State = iota
	Working
	Question
	Ready
	Failed
	Plan // waits for the user to approve it
)

type Speaker byte

const (
	You Speaker = iota
	Agent
	System
)

type Message struct {
	Who  Speaker   `json:"who"`
	Text string    `json:"text"`
	Time time.Time `json:"time"`
}

type Build struct {
	N         int       `json:"n"`
	File      string    `json:"file"` // name in builds/
	KeepsDisk bool      `json:"keeps_disk,omitempty"`
	Help      bool      `json:"help,omitempty"`  // HELP returns to the editor
	Final     bool      `json:"final,omitempty"` // the user wanted it without HELP
	Time      time.Time `json:"time"`
}

type Project struct {
	ID       string    `json:"-"`
	Name     string    `json:"name"`
	Agent    string    `json:"agent"`
	Session  string    `json:"session,omitempty"`
	State    State     `json:"state"`
	Status   string    `json:"status"`
	Plan     string    `json:"plan,omitempty"`     // shown to the user, not approved yet
	Approved bool      `json:"approved,omitempty"` // the agent may build
	Launched bool      `json:"launched,omitempty"` // the Atari left to run it
	Pending  []string  `json:"pending,omitempty"`  // said, not yet given to the agent
	Messages []Message `json:"messages"`
	Builds   []Build   `json:"builds,omitempty"`
	Updated  time.Time `json:"updated"`

	dir string
}

// Store is the folder that holds all projects. Its callers do the locking.
type Store struct {
	dir      string
	projects []*Project
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(filepath.Join(path, "state.json"))
		if errors.Is(err, os.ErrNotExist) || !e.IsDir() {
			continue
		} else if err != nil {
			return nil, err
		}
		p := &Project{ID: e.Name(), dir: path}
		if err := json.Unmarshal(data, p); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Join(path, "state.json"), err)
		}
		if p.State == Working {
			p.State, p.Status = Failed, "Interrupted. Say \"continue\"."
			p.Pending = nil
		}
		// Apps from before there were plans.
		p.Approved = p.Approved || len(p.Builds) > 0 && p.Plan == ""
		s.projects = append(s.projects, p)
	}
	return s, nil
}

// List returns the projects, last used first.
func (s *Store) List() []*Project {
	out := append([]*Project(nil), s.projects...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out
}

// Create makes a project named after the first words of the idea.
func (s *Store) Create(idea, agent string) (*Project, error) {
	name := nameFrom(idea)
	id := slug(name)
	for n := 2; ; n++ {
		err := os.Mkdir(filepath.Join(s.dir, id), 0o755)
		if err == nil {
			break
		} else if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		id = fmt.Sprintf("%s-%d", slug(name), n)
	}
	p := &Project{ID: id, Name: name, Agent: agent, dir: filepath.Join(s.dir, id)}
	for _, d := range []string{p.AppDir(), p.BuildDir()} {
		if err := os.Mkdir(d, 0o755); err != nil {
			return nil, err
		}
	}
	if err := p.Save(); err != nil {
		return nil, err
	}
	s.projects = append(s.projects, p)
	return p, nil
}

func (p *Project) AppDir() string   { return filepath.Join(p.dir, "app") }
func (p *Project) BuildDir() string { return filepath.Join(p.dir, "builds") }

// Latest returns the newest build, or nil.
func (p *Project) Latest() *Build {
	if len(p.Builds) == 0 {
		return nil
	}
	return &p.Builds[len(p.Builds)-1]
}

// Save writes the state so that a crash leaves either the old or the new file.
func (p *Project) Save() error {
	p.Updated = time.Now()
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(p.dir, "state.json.new")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(p.dir, "state.json"))
}

var filler = map[string]bool{"a": true, "an": true, "the": true, "make": true, "me": true, "write": true,
	"build": true, "create": true, "please": true, "i": true, "want": true, "would": true, "like": true,
	"can": true, "you": true, "to": true, "program": true, "app": true, "that": true, "of": true}

func nameFrom(idea string) string {
	var words []string
	for _, w := range strings.FieldsFunc(idea, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) {
		if len(words) == 0 && filler[strings.ToLower(w)] {
			continue
		}
		if len(strings.Join(words, " "))+len(w) >= 20 {
			break
		}
		words = append(words, w)
	}
	if len(words) == 0 {
		return "New app"
	}
	name := strings.Join(words, " ")
	return strings.ToUpper(name[:1]) + name[1:]
}

func slug(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), " ", "-")
}
