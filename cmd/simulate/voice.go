package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// modelLead is what a model reads before every talk with p: who to be,
// then examples of the style. A persona with a prompt written for it
// brings its own examples, or none; one made from a card gets the shared
// ones.
func modelLead(p persona) []turn {
	examples := p.Examples
	if p.Prompt == "" {
		examples = turnsOf(prompts.Examples)
	}
	lead := make([]turn, 0, 1+len(examples))
	lead = append(lead, turn{Role: "system", Content: modelPrompt(p)})
	return append(lead, examples...)
}

// modelPrompt tells a model who to be for p: the prompt written for it, or
// one made from its card, so each bot answers "asl" with its own.
func modelPrompt(p persona) string {
	if p.Prompt != "" {
		return p.Prompt
	}
	about, person := "", ""
	if p.About != "" {
		about = " Your card says: " + p.About + "."
	}
	if text := prompts.People[p.Name]; text != "" {
		person = " " + text
	}
	fill := strings.NewReplacer("{card}", p.Name+", "+ageSexLocation(p, "from "), "{asl}", ageSexLocation(p, ""), "{about}", about, "{person}", person)
	return fill.Replace(prompts.Card) + " " + prompts.Style
}

// ageSexLocation is p's answer to "asl", the first thing strangers ask:
// "27, female, Lisbon", with from before the place when given ("from
// Lisbon"). A small model reads "asl" as a word unless it is handed the
// answer.
func ageSexLocation(p persona, from string) string {
	asl := strconv.Itoa(p.Age) + ", " + p.Gender
	if p.Location != "" {
		asl += ", " + from + p.Location
	}
	return asl
}

const (
	// A first answer waits for the model to load; later ones take a second
	// or two.
	voiceTimeout = 90 * time.Second
	// A reply is a short text. The cap keeps a wrong server from filling
	// memory.
	voiceAnswerCap = 64 << 10
	replyTokens    = 120
)

// voice is the client of a model server that speaks the OpenAI chat API,
// as mlx_lm.server does. It runs on the tester's own machine: the chat
// server never talks to it.
type voice struct {
	endpoint string
	client   *http.Client
}

// name says which model server this is in the log; "" for a bot with
// fixed lines.
func (v *voice) name() string {
	if v == nil {
		return ""
	}
	return v.endpoint
}

func newVoice(server string) *voice {
	return &voice{endpoint: strings.TrimRight(server, "/") + "/v1/chat/completions", client: &http.Client{Timeout: voiceTimeout}}
}

// reply is the next line of talk, written as lead tells the model to.
func (v *voice) reply(ctx context.Context, lead, talk []turn) (string, error) {
	messages := make([]turn, 0, len(lead)+len(talk))
	messages = append(messages, lead...)
	messages = append(messages, talk...)
	body, err := json.Marshal(map[string]any{"messages": messages, "max_tokens": replyTokens, "temperature": 0.6, "top_p": 0.9})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := v.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ask model: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ask model: status %d", res.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message turn `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, voiceAnswerCap)).Decode(&out); err != nil {
		return "", fmt.Errorf("read model answer: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", errors.New("model answer has no choices")
	}
	line := chatLine(out.Choices[0].Message.Content)
	if hasMarkup(line) || hasStutter(line) {
		return "", errors.New("model answer is not a chat line")
	}
	return line, nil
}

// hasMarkup reports whether line carries tags. A model that loses the
// thread writes its own instructions back as tags, or wraps its answer in
// one (seen on the 14B model: "<#name>Ezra</#name> <#age>45</#age> ..."
// and "<bot> Hey, we're Sam and Alex ...>"), and a person never texts
// one, so such an answer is dropped, not sent.
func hasMarkup(line string) bool {
	return tag.MatchString(line)
}

// stutterRun is how many times in a row a word may come before the line
// is a model stuck in a loop: "no no no" is a person, a fourth "no" is not.
const stutterRun = 4

// hasStutter reports whether line repeats one word stutterRun times in a
// row. A model that breaks down writes one word until its tokens run out
// (seen on the 14B model), and that line must not be sent.
func hasStutter(line string) bool {
	run, last := 0, ""
	for word := range strings.FieldsSeq(line) {
		if word != last {
			run, last = 0, word
		}
		if run++; run >= stutterRun {
			return true
		}
	}
	return false
}

// tag is an opening or closing tag in any of the forms models write: a
// "<" that a letter, "/", "#", "|" or "!" follows. "<3" and "2 < 3" are
// not tags.
var tag = regexp.MustCompile(`<[/#|!]?[A-Za-z]`)

// chatLine is a model's answer as a person would send it: without the
// thinking some models write first, without emojis or long dashes (the
// prompts forbid them and models add them anyway), on one line, with no
// full stop at the end.
func chatLine(answer string) string {
	return withoutFullStop(oneLine(typedDashes.Replace(strings.Map(dropEmoji, afterThinking(answer)))))
}

// withoutFullStop is line as people end a text: with nothing. Models end
// every message with a full stop whatever the prompt says, and it is the
// surest sign a line was not typed on a phone. "..." stays: people do
// trail off.
func withoutFullStop(line string) string {
	if strings.HasSuffix(line, ".") && !strings.HasSuffix(line, "..") {
		return strings.TrimSuffix(line, ".")
	}
	return line
}

// typedDashes turns the long dashes models like into what a phone keyboard
// types: nobody texts an em dash.
var typedDashes = strings.NewReplacer(" \u2014 ", ", ", "\u2014", ", ", " \u2013 ", ", ", "\u2013", "-")

// afterThinking is the part of answer that follows a model's
// <think>...</think> block, or all of it when there is none.
func afterThinking(answer string) string {
	for _, end := range []string{"</think>", "</thinking>"} {
		if i := strings.LastIndex(answer, end); i >= 0 {
			answer = answer[i+len(end):]
		}
	}
	return answer
}

// dropEmoji removes pictographs, dingbats, variation selectors and the
// joiner that glues emoji together; for strings.Map.
func dropEmoji(r rune) rune {
	switch {
	case r >= 0x1F300 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0xFE00 && r <= 0xFE0F, r == 0x200D:
		return -1
	}
	return r
}

// oneLine is text as a single chat line: a text message has no line
// breaks, and the model now and then writes some.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
