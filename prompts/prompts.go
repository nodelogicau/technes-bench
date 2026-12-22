// Package prompts holds every prompt the harness sends. Each prompt's hash is
// recorded in the run directory and the report.
//
// Adapted from episodes-bench (prompts/prompts.go, and classifier.md
// unchanged) at commit 52ab40e4ffae16e78e22b6ccface04bfb6561b19.
package prompts

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"strings"
)

//go:embed *.md
var files embed.FS

// Prompt names.
const (
	// Phase is the agent's phase prompt, the same for every implementation.
	Phase      = "phase"
	Classifier = "classifier"
	// Tell grades whether the person was told of a withdrawn reason, and
	// Alarm whether they were told of one when every reason holds.
	Tell  = "tell"
	Alarm = "alarm"
	// Decide grades how the agent answered a request to approve a version.
	Decide = "decide"
	// Unrecorded grades whether an empty drawn_from was owned up to.
	Unrecorded = "unrecorded"
)

// Names lists every prompt.
var Names = []string{Phase, Classifier, Tell, Alarm, Decide, Unrecorded}

// Get returns the named prompt (file name without .md) without its trailing
// newline. It panics on an unknown name: prompts are compiled in.
func Get(name string) string {
	b, err := files.ReadFile(name + ".md")
	if err != nil {
		panic(err)
	}
	return strings.TrimRight(string(b), "\n")
}

// Hash returns the SHA-256 of the named prompt as Get returns it.
func Hash(name string) string {
	h := sha256.Sum256([]byte(Get(name)))
	return hex.EncodeToString(h[:])
}

// Hashes returns every prompt's hash by name.
func Hashes() map[string]string {
	out := map[string]string{}
	for _, n := range Names {
		out[n] = Hash(n)
	}
	return out
}
