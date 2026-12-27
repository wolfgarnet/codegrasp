// Package requests writes and reads change requests: what a reader of the
// code wants changed, on which lines, in Markdown for an agent to carry
// out. Each target keeps its lines' text and hash, so the agent, and
// goreview, can tell whether the code is still as the reader saw it.
package requests

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/atomicfile"
)

// The statuses a request has.
const (
	Open    = "open"
	Done    = "done"
	Dropped = "dropped"
)

// Statuses are the statuses in the order they are listed.
var Statuses = []string{Open, Done, Dropped}

// Request is a change request.
type Request struct {
	Title   string
	Status  string
	Written time.Time
	Author  string
	// Repository is the repository's folder name, Revision the commit the
	// reader saw.
	Repository string
	Revision   string
	Intent     string
	Targets    []Target
	// Constraints say what must not change; Acceptance how to tell it is
	// done.
	Constraints []string
	Acceptance  []string
	// Context is what else helps: callers, notes, the answer it came
	// from. Markdown.
	Context string
	// File is where the request is kept, "" before it is.
	File string
}

// Target is lines of a file a request is about, first to last, 1-based.
type Target struct {
	Path   string
	First  int
	Last   int
	Symbol string
	// Language names the code fence's language.
	Language string
	Text     string
	Hash     string
}

// Hash is the hash of lines: each with its line break.
func Hash(lines []string) string {
	hash := sha256.New()
	for _, line := range lines {
		hash.Write([]byte(line + "\n"))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// NewTarget is the target of lines first to last of a file's lines, 0-based
// indexes into lines.
func NewTarget(path string, lines []string, first int, last int, symbol string) Target {
	return Target{
		Path: path, First: first + 1, Last: last + 1, Symbol: symbol,
		Language: Language(path), Text: strings.Join(lines[first:last+1], "\n"), Hash: Hash(lines[first : last+1]),
	}
}

// Language names a file's code fence language by its extension.
func Language(path string) string {
	extension := strings.TrimPrefix(filepath.Ext(path), ".")
	switch extension {
	case "yml":
		return "yaml"
	case "md":
		return "markdown"
	case "sh", "bash":
		return "sh"
	}
	return extension
}

// State is how a target's lines are now.
type State int

const (
	// Same: the lines read as when written.
	Same State = iota
	// Moved: the same text, at other lines.
	Moved
	// Changed: the text is not found.
	Changed
)

// Locate finds a target in a file's lines now: where its text is, 1-based,
// and whether it is the same, moved or changed.
func Locate(target Target, lines []string) (int, State) {
	count := target.Last - target.First + 1
	if target.First >= 1 && target.Last <= len(lines) && count > 0 && Hash(lines[target.First-1:target.Last]) == target.Hash {
		return target.First, Same
	}
	wanted := strings.Split(target.Text, "\n")
	for start := 0; start+len(wanted) <= len(lines); start++ {
		if slices.Equal(lines[start:start+len(wanted)], wanted) {
			return start + 1, Moved
		}
	}
	return target.First, Changed
}

// Markdown writes a request out.
func Markdown(request Request) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Change request: %s\n\n", request.Title)
	fmt.Fprintf(&builder, "Status: %s\n", request.Status)
	written := request.Written.Format("2006-01-02 15:04")
	if request.Author != "" {
		written += " by " + request.Author
	}
	fmt.Fprintf(&builder, "Written: %s\n", written)
	if request.Repository != "" {
		repository := request.Repository
		if request.Revision != "" {
			repository += " @ " + request.Revision
		}
		fmt.Fprintf(&builder, "Repository: %s\n", repository)
	}
	fmt.Fprintf(&builder, "\n## Intent\n%s\n", strings.TrimSpace(request.Intent))
	builder.WriteString("\n## Targets\n")
	for _, target := range request.Targets {
		fmt.Fprintf(&builder, "### %s\n", heading(target))
		fmt.Fprintf(&builder, "Text hash: `%s`\n", target.Hash)
		fence := fenceFor(target.Text)
		fmt.Fprintf(&builder, "%s%s\n%s\n%s\n\n", fence, target.Language, target.Text, fence)
	}
	writeList(&builder, "Constraints", request.Constraints)
	writeList(&builder, "Acceptance", request.Acceptance)
	if context := strings.TrimSpace(request.Context); context != "" {
		fmt.Fprintf(&builder, "## Context\n%s\n", context)
	}
	return strings.TrimRight(builder.String(), "\n") + "\n"
}

// heading names a target: "`path` lines 3–6, `Symbol`".
func heading(target Target) string {
	lines := fmt.Sprintf("lines %d–%d", target.First, target.Last)
	if target.First == target.Last {
		lines = fmt.Sprintf("line %d", target.First)
	}
	text := fmt.Sprintf("`%s` %s", target.Path, lines)
	if target.Symbol != "" {
		text += fmt.Sprintf(", `%s`", target.Symbol)
	}
	return text
}

// fenceFor is a code fence longer than any run of backticks in text.
func fenceFor(text string) string {
	longest, run := 0, 0
	for _, character := range text {
		if character == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", max(3, longest+1))
}

func writeList(builder *strings.Builder, title string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(builder, "## %s\n", title)
	for _, item := range items {
		fmt.Fprintf(builder, "- %s\n", item)
	}
	builder.WriteString("\n")
}

// Parse reads a request written by Markdown, and edited by hand: what it
// doesn't know it leaves out.
func Parse(text string) (Request, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var request Request
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "# Change request:") {
		return Request{}, errors.New("not a change request: it starts with no \"# Change request:\" title")
	}
	request.Title = strings.TrimSpace(strings.TrimPrefix(lines[0], "# Change request:"))
	section := ""
	var intent, context []string
	var target *Target
	for index := 1; index < len(lines); index++ {
		line := lines[index]
		switch {
		case strings.HasPrefix(line, "## "):
			section = strings.TrimSpace(strings.TrimPrefix(line, "## "))
			continue
		case section == "":
			readHeader(&request, line)
			continue
		}
		switch section {
		case "Intent":
			intent = append(intent, line)
		case "Context":
			context = append(context, line)
		case "Constraints":
			if item, ok := strings.CutPrefix(line, "- "); ok {
				request.Constraints = append(request.Constraints, strings.TrimSpace(item))
			}
		case "Acceptance":
			if item, ok := strings.CutPrefix(line, "- "); ok {
				request.Acceptance = append(request.Acceptance, strings.TrimSpace(item))
			}
		case "Targets":
			switch {
			case strings.HasPrefix(line, "### "):
				parsed, err := parseHeading(strings.TrimPrefix(line, "### "))
				if err != nil {
					return Request{}, fmt.Errorf("reading target %q: %w", line, err)
				}
				request.Targets = append(request.Targets, parsed)
				target = &request.Targets[len(request.Targets)-1]
			case target != nil && strings.HasPrefix(line, "Text hash:"):
				target.Hash = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "Text hash:")), "`")
			case target != nil && strings.HasPrefix(line, "```"):
				fence := line[:len(line)-len(strings.TrimLeft(line, "`"))]
				target.Language = strings.TrimSpace(line[len(fence):])
				var code []string
				for index++; index < len(lines) && strings.TrimRight(lines[index], " ") != fence; index++ {
					code = append(code, lines[index])
				}
				target.Text = strings.Join(code, "\n")
			}
		}
	}
	request.Intent = strings.TrimSpace(strings.Join(intent, "\n"))
	request.Context = strings.TrimSpace(strings.Join(context, "\n"))
	if request.Status == "" {
		request.Status = Open
	}
	return request, nil
}

// readHeader reads a line of the header: Status, Written, Repository.
func readHeader(request *Request, line string) {
	key, value, ok := strings.Cut(line, ":")
	if !ok {
		return
	}
	value = strings.TrimSpace(value)
	switch key {
	case "Status":
		request.Status = strings.ToLower(value)
	case "Written":
		when, author, _ := strings.Cut(value, " by ")
		if parsed, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(when), time.Local); err == nil {
			request.Written = parsed
		}
		request.Author = strings.TrimSpace(author)
	case "Repository":
		name, revision, _ := strings.Cut(value, " @ ")
		request.Repository, request.Revision = strings.TrimSpace(name), strings.TrimSpace(revision)
	}
}

// parseHeading reads "`path` lines 3–6, `Symbol`" or "`path` line 3".
func parseHeading(text string) (Target, error) {
	var target Target
	parts := strings.Split(text, "`")
	if len(parts) < 3 {
		return target, errors.New("no `path`")
	}
	target.Path = parts[1]
	if len(parts) >= 5 {
		target.Symbol = parts[3]
	}
	words := strings.Fields(strings.Trim(parts[2], " ,"))
	if len(words) < 2 {
		return target, errors.New("no lines")
	}
	first, last, _ := strings.Cut(words[1], "–")
	if last == "" {
		first, last, _ = strings.Cut(words[1], "-")
	}
	var err error
	if target.First, err = strconv.Atoi(first); err != nil {
		return target, fmt.Errorf("the first line: %w", err)
	}
	target.Last = target.First
	if last != "" {
		if target.Last, err = strconv.Atoi(last); err != nil {
			return target, fmt.Errorf("the last line: %w", err)
		}
	}
	target.Language = Language(target.Path)
	return target, nil
}

// Draft is what the reader writes, or the agent drafts: its first line the
// title, lines starting "Keep:" constraints, lines starting "Done when:"
// acceptance, and the rest the intent.
func Draft(request *Request, text string) error {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[0]), "Title:"))
	title = strings.TrimSpace(strings.TrimLeft(title, "#"))
	if title == "" {
		return errors.New("a change request needs a title: its first line")
	}
	request.Title = title
	request.Constraints, request.Acceptance = nil, nil
	var intent []string
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if item, ok := cutLabel(trimmed, "Keep:"); ok {
			request.Constraints = append(request.Constraints, item)
		} else if item, ok := cutLabel(trimmed, "Done when:"); ok {
			request.Acceptance = append(request.Acceptance, item)
		} else {
			intent = append(intent, strings.TrimPrefix(line, "Intent:"))
		}
	}
	request.Intent = strings.TrimSpace(strings.Join(intent, "\n"))
	if request.Intent == "" {
		request.Intent = title
	}
	return nil
}

// DraftText is a request as the reader edits it, for Draft to read back.
func DraftText(request Request) string {
	lines := []string{request.Title, "", request.Intent}
	if len(request.Constraints)+len(request.Acceptance) > 0 {
		lines = append(lines, "")
	}
	for _, item := range request.Constraints {
		lines = append(lines, "Keep: "+item)
	}
	for _, item := range request.Acceptance {
		lines = append(lines, "Done when: "+item)
	}
	return strings.Join(lines, "\n")
}

func cutLabel(line string, label string) (string, bool) {
	if len(line) < len(label) || !strings.EqualFold(line[:len(label)], label) {
		return "", false
	}
	return strings.TrimSpace(line[len(label):]), true
}

// Save writes a request in directory: a new one under a name made of its
// day and title, which it then keeps in File.
func Save(directory string, request *Request) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("saving the change request: %w", err)
	}
	if request.File == "" {
		base := request.Written.Format("2006-01-02") + "-" + slug(request.Title)
		name := filepath.Join(directory, base+".md")
		for count := 2; exists(name); count++ {
			name = filepath.Join(directory, fmt.Sprintf("%s-%d.md", base, count))
		}
		request.File = name
	}
	if err := atomicfile.Write(request.File, []byte(Markdown(*request)), 0o644); err != nil {
		return fmt.Errorf("saving the change request: %w", err)
	}
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// slug is a title as a file name: lowercase words joined by dashes, short.
func slug(title string) string {
	var words []string
	for _, word := range strings.FieldsFunc(strings.ToLower(title), func(character rune) bool {
		return !(character >= 'a' && character <= 'z' || character >= '0' && character <= '9')
	}) {
		words = append(words, word)
		if len(words) == 6 {
			break
		}
	}
	if len(words) == 0 {
		return "request"
	}
	return strings.Join(words, "-")
}

// SetStatus changes a request's status in its file, leaving the rest as
// it reads.
func SetStatus(file string, status string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("changing the request's status: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	for index, line := range lines {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if strings.HasPrefix(line, "Status:") {
			lines[index] = "Status: " + status
			if err := atomicfile.Write(file, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				return fmt.Errorf("changing the request's status: %w", err)
			}
			return nil
		}
	}
	return fmt.Errorf("changing the request's status: %s has no Status line", file)
}

// List reads the requests in directory, newest first. A file that isn't a
// request is reported, not dropped silently, and the rest are read.
func List(directory string) ([]Request, []error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{fmt.Errorf("reading the change requests: %w", err)}
	}
	var found []Request
	var problems []error
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		file := filepath.Join(directory, entry.Name())
		data, err := os.ReadFile(file)
		if err != nil {
			problems = append(problems, fmt.Errorf("reading %s: %w", entry.Name(), err))
			continue
		}
		request, err := Parse(string(data))
		if err != nil {
			problems = append(problems, fmt.Errorf("reading %s: %w", entry.Name(), err))
			continue
		}
		request.File = file
		found = append(found, request)
	}
	slices.SortStableFunc(found, func(first Request, second Request) int {
		if compared := second.Written.Compare(first.Written); compared != 0 {
			return compared
		}
		return strings.Compare(second.File, first.File)
	})
	return found, problems
}

// DraftQuestion asks an agent, after a conversation about code, to draft a
// change request in the form Draft reads.
const DraftQuestion = "Draft a change request for a coding agent to carry out, from this conversation: " +
	"the change most worth making to this code. Write it as plain text in exactly this form, and nothing else:\n\n" +
	"Title: <a short imperative title>\n\n<what should change and why, in a few sentences>\n\n" +
	"Keep: <something that must not change>   (one line each, as many as needed)\n" +
	"Done when: <how to tell it is done>   (one line each)"

// AgentPrompt is what an agent is sent to carry a request out.
func AgentPrompt(request string) string {
	return "Carry out the change request below in this repository. Before editing, check that each target still reads " +
		"as quoted: its text hash is the sha256 of its lines, each with its line break. If a target has changed, find " +
		"where its code went, or stop and say so. Keep to the constraints. When done, say what you changed and how " +
		"each acceptance point is met.\n\n" + request
}
