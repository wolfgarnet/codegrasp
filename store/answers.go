package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/wolfgarnet/pixframe/atomicfile"
)

// Answer is an agent's answer about a piece of code, kept so asking again
// shows it at once. Hash is the code's when asked: another hash now says
// the code changed since, and the answer may be stale.
type Answer struct {
	Path string `json:"path"`
	// Symbol is the Go declaration asked about, "Name" or "Type.Method",
	// or for other code its unit's name.
	Symbol   string    `json:"symbol"`
	Kind     string    `json:"kind"`
	Question string    `json:"question"`
	Agent    string    `json:"agent"`
	Hash     string    `json:"hash"`
	Text     string    `json:"text"`
	Written  time.Time `json:"written"`
}

// Answers are the answers kept for a repository, in a file of their own
// beside the checks, so many answers don't slow reading the checks.
type Answers struct {
	path string
	list []Answer
}

// AnswersPath is where answers are kept for the checks at checksPath.
func AnswersPath(checksPath string) string {
	return filepath.Join(filepath.Dir(checksPath), "answers.json")
}

// OpenAnswers reads the answers at path; a missing file is none.
func OpenAnswers(path string) (*Answers, error) {
	answers := &Answers{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return answers, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading answers: %w", err)
	}
	if err := json.Unmarshal(data, &answers.list); err != nil {
		return nil, fmt.Errorf("reading answers %s: %w", path, err)
	}
	return answers, nil
}

// Latest is the newest answer of a kind about a symbol in a file.
func (answers *Answers) Latest(path string, symbol string, kind string) (Answer, bool) {
	var found Answer
	ok := false
	for _, answer := range answers.list {
		if answer.Path == path && answer.Symbol == symbol && answer.Kind == kind && (!ok || answer.Written.After(found.Written)) {
			found, ok = answer, true
		}
	}
	return found, ok
}

// Has says some answer is kept about a symbol in a file.
func (answers *Answers) Has(path string, symbol string) bool {
	for _, answer := range answers.list {
		if answer.Path == path && answer.Symbol == symbol {
			return true
		}
	}
	return false
}

// Keep keeps an answer, in place of one of the same kind and question
// about the same symbol, and writes the file.
func (answers *Answers) Keep(answer Answer) error {
	kept := answers.list[:0:0]
	for _, old := range answers.list {
		if old.Path != answer.Path || old.Symbol != answer.Symbol || old.Kind != answer.Kind || old.Question != answer.Question {
			kept = append(kept, old)
		}
	}
	kept = append(kept, answer)
	data, err := json.MarshalIndent(kept, "", "\t")
	if err != nil {
		return fmt.Errorf("saving answers: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(answers.path), 0o755); err != nil {
		return fmt.Errorf("saving answers: %w", err)
	}
	if err := atomicfile.Write(answers.path, data, 0o644); err != nil {
		return fmt.Errorf("saving answers: %w", err)
	}
	answers.list = kept
	return nil
}
