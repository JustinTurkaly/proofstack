// Package features reads a feature map: a features/ folder with a README
// index and one Markdown file per user-facing feature. Each feature says how
// a user reaches it and which requirements and plans cover it, so coverage
// can report the features that nothing tests yet.
package features

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Sections every feature file has, in order. A heading counts when it
// starts with the name, so "How to get to it (user point of view)" is fine.
var Sections = []string{"Sub-features", "How to get to it", "Driving it", "Gotchas"}

// Map is a features folder.
type Map struct {
	Dir      string    `json:"dir"`
	Features []Feature `json:"features"` // in README order, then any the index leaves out
	Issues   []Issue   `json:"issues,omitempty"`
}

// Feature is one feature file.
type Feature struct {
	File         string   `json:"file"` // relative to the folder
	Title        string   `json:"title"`
	Requirements []string `json:"requirements,omitempty"`
	// Plans are test folders or Plan IR files, relative to the folder that
	// holds features/ (usually the repo root).
	Plans []string `json:"plans,omitempty"`
}

// Issue is something wrong with how the map is written, by file and line.
type Issue struct {
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

func (i Issue) String() string {
	if i.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", i.File, i.Line, i.Message)
	}
	return fmt.Sprintf("%s: %s", i.File, i.Message)
}

var (
	mdLink  = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	idList  = regexp.MustCompile(`[,\s]+`)
	covered = regexp.MustCompile(`(?i)^[-*+]\s*(?:\*\*|__)?(requirements|plans)\s*(?:\*\*|__)?\s*:\s*(?:\*\*|__)?\s*(.*)$`)
)

// Read reads the features folder dir. Only a folder that can't be read is
// an error; what is wrong inside it comes back as Issues.
func Read(dir string) (*Map, error) {
	m := &Map{Dir: dir}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && !strings.EqualFold(e.Name(), "README.md") {
			files[e.Name()] = true
		}
	}
	var order []string
	indexed := map[string]bool{}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		m.Issues = append(m.Issues, Issue{File: "README.md", Message: "there is no README.md; list each feature file in one"})
	} else {
		for n, line := range strings.Split(string(readme), "\n") {
			for _, g := range mdLink.FindAllStringSubmatch(line, -1) {
				name, ok := featureLink(g[1])
				if !ok || indexed[name] {
					continue
				}
				indexed[name] = true
				if !files[name] {
					m.Issues = append(m.Issues, Issue{File: "README.md", Line: n + 1, Message: fmt.Sprintf("links %s, which isn't in the folder", name)})
					continue
				}
				order = append(order, name)
			}
		}
	}
	var rest []string
	for name := range files {
		if !indexed[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	for _, name := range rest {
		m.Issues = append(m.Issues, Issue{File: name, Message: "isn't listed in README.md"})
	}
	for _, name := range append(order, rest...) {
		f, issues, err := readFeature(dir, name)
		if err != nil {
			return nil, err
		}
		m.Features = append(m.Features, f)
		m.Issues = append(m.Issues, issues...)
	}
	return m, nil
}

// featureLink is the feature file a README link points at, when it points
// at a Markdown file in the folder itself: other links are not features.
func featureLink(target string) (string, bool) {
	if i := strings.IndexAny(target, "#?"); i >= 0 {
		target = target[:i]
	}
	if u, err := url.PathUnescape(target); err == nil {
		target = u
	}
	if strings.Contains(target, ":") || !strings.HasSuffix(strings.ToLower(target), ".md") {
		return "", false
	}
	name := filepath.Clean(target)
	if strings.ContainsAny(name, `/\`) || strings.EqualFold(name, "README.md") {
		return "", false
	}
	return name, true
}

func readFeature(dir, name string) (Feature, []Issue, error) {
	f := Feature{File: name}
	fh, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return f, nil, err
	}
	defer fh.Close()
	var issues []Issue
	seen := map[string]bool{}
	section := ""
	fence := ""
	sc := bufio.NewScanner(fh)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		// Headings inside code blocks are examples, not sections.
		if fence == "" && (strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")) {
			fence = line[:3]
			continue
		} else if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "# ") && f.Title == "":
			f.Title = strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "## "):
			section = strings.TrimSpace(line[3:])
			for _, want := range Sections {
				if strings.HasPrefix(strings.ToLower(section), strings.ToLower(want)) {
					seen[want] = true
				}
			}
		case strings.HasPrefix(strings.ToLower(section), "covered by"):
			g := covered.FindStringSubmatch(line)
			if g == nil {
				continue
			}
			var vals []string
			for _, v := range idList.Split(strings.Trim(g[2], " `"), -1) {
				if v = strings.Trim(v, "`"); v != "" {
					vals = append(vals, v)
				}
			}
			if strings.EqualFold(g[1], "requirements") {
				f.Requirements = append(f.Requirements, vals...)
			} else {
				f.Plans = append(f.Plans, vals...)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return f, nil, err
	}
	if f.Title == "" {
		f.Title = strings.TrimSuffix(name, ".md")
		issues = append(issues, Issue{File: name, Line: 1, Message: "has no \"# Title\" line"})
	}
	for _, want := range Sections {
		if !seen[want] {
			issues = append(issues, Issue{File: name, Message: fmt.Sprintf("has no \"## %s\" section", want)})
		}
	}
	return f, issues, nil
}
