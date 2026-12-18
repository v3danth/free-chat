package main

import (
	_ "embed"
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

// The prompts are words to tune by reading chats, not code: they live in
// one file a tester can change without touching Go, and it is built into
// the program so a run needs no path to it.
//
//go:embed prompts.yaml
var promptFile []byte

// prompts is what every model-written bot is told. A broken prompts.yaml
// is a mistake in the build, so it stops the program at start, before any
// bot signs up.
var prompts = mustReadPrompts(promptFile)

// promptBook is prompts.yaml. Each field is explained in the file, where
// the person changing it reads.
type promptBook struct {
	Card          string            `yaml:"card"`
	People        map[string]string `yaml:"people"`
	Style         string            `yaml:"style"`
	Examples      []exchange        `yaml:"examples"`
	Sneha         string            `yaml:"sneha"`
	SnehaRules    string            `yaml:"sneha_rules"`
	SnehaExamples []exchange        `yaml:"sneha_examples"`
}

// exchange is one message from the other person and the bot's reply to it.
type exchange struct {
	Them string `yaml:"them"`
	You  string `yaml:"you"`
}

func mustReadPrompts(file []byte) promptBook {
	book, err := readPrompts(file)
	if err != nil {
		panic(fmt.Sprintf("prompts.yaml: %v", err))
	}
	return book
}

// readPrompts parses the prompt file and refuses one with a part missing:
// an empty prompt would let a model write as itself, an assistant.
func readPrompts(file []byte) (promptBook, error) {
	var book promptBook
	if err := yaml.Unmarshal(file, &book); err != nil {
		return promptBook{}, fmt.Errorf("parse: %w", err)
	}
	for name, text := range map[string]string{"card": book.Card, "style": book.Style, "sneha": book.Sneha, "sneha_rules": book.SnehaRules} {
		if text == "" {
			return promptBook{}, errors.New(name + " is empty")
		}
	}
	for _, e := range append(append([]exchange{}, book.Examples...), book.SnehaExamples...) {
		if e.Them == "" || e.You == "" {
			return promptBook{}, errors.New("an example needs both them and you")
		}
	}
	return book, nil
}

// turnsOf is the examples as the turns a model reads: the other person
// speaks as the user, the bot as the assistant.
func turnsOf(examples []exchange) []turn {
	turns := make([]turn, 0, 2*len(examples))
	for _, e := range examples {
		turns = append(turns, turn{Role: "user", Content: e.Them}, turn{Role: "assistant", Content: e.You})
	}
	return turns
}
