package composer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
	"campaign-composer/internal/visible"
)

// The tools of the segment stage. None of them creates or sends a campaign.
const (
	ProposeSegment    = "propose_segment"
	AskClarification  = "ask_clarification"
	ReportUnsupported = "report_unsupported"
)

// Kind is how a brief ended up.
type Kind string

const (
	Rule        Kind = "rule"
	Question    Kind = "question"
	Unsupported Kind = "unsupported"
)

// Result is what a brief became: a rule, a question to the marketer or the
// reason why it cannot be served.
type Result struct {
	Kind Kind
	Rule segment.Rule
	Text string // why it is unsupported, as the marketer reads it

	Questions []Asked // of a Question
	// Of a Rule: the channels the brief names, nil if it names none, whether it
	// asks for Turkish, and its words about the tone.
	Channels *content.Channels
	Turkish  bool
	Tone     string
}

// maxSteps is the number of responses a brief may take.
const maxSteps = 5

// ErrNoRule says that no step gave a result.
var ErrNoRule = errors.New("no valid rule within the steps of the loop")

// Compose asks client for the segment of brief, written on the day today. The
// first rule that segment accepts is final: the client is not called again.
// answers are those the marketer has given about this brief, in order.
func Compose(ctx context.Context, client llm.Client, brief string, today calendar.Date, answers ...Answer) (Result, error) {
	// The brief goes in as one string of a JSON object, apart from the instructions.
	first, err := json.Marshal(map[string]string{
		"today":  fmt.Sprintf("%04d-%02d-%02d", today.Year, today.Month, today.Day),
		"source": "typed by the marketer",
		"brief":  brief,
	})
	if err != nil {
		return Result{}, fmt.Errorf("brief: %w", err)
	}
	messages := []llm.Message{{Text: string(first)}}
	for range maxSteps {
		response, err := client.Respond(ctx, llm.Request{
			System: system, Tools: slices.Clone(tools), Messages: slices.Clone(messages),
		})
		if err == nil {
			err = ctx.Err() // an answer after the time limit is not taken
		}
		if err != nil {
			return Result{}, fmt.Errorf("llm: %w", err)
		}
		messages = append(messages, llm.Message{Assistant: &response})

		switch len(response.Calls) {
		case 0:
			messages = append(messages, llm.Message{Text: "Call exactly one tool."})
		case 1:
			result, wrong := run(response.Calls[0])
			if wrong == "" {
				return result, nil
			}
			messages = append(messages, refuse(response.Calls, wrong))
		default:
			messages = append(messages, refuse(response.Calls, "Call exactly one tool; none of these was run."))
		}
	}
	return Result{}, ErrNoRule
}

// refuse answers every call with an error.
func refuse(calls []llm.ToolCall, why string) llm.Message {
	results := make([]llm.ToolResult, len(calls))
	for i, c := range calls {
		results[i] = llm.ToolResult{CallID: c.ID, Content: why, IsError: true}
	}
	return llm.Message{Results: results}
}

// run runs one call. wrong is what goes back to the LLM if it gave no result.
func run(call llm.ToolCall) (result Result, wrong string) {
	switch call.Name {
	case ProposeSegment:
		rule, problems := ParseRule(call.Input)
		if len(problems) == 0 {
			return Result{Kind: Rule, Rule: rule}, ""
		}
		content, err := json.Marshal(problems)
		if err != nil {
			return Result{}, "The rule is invalid."
		}
		return Result{}, string(content)
	case AskClarification:
		return textResult(Question, call.Input, "question")
	case ReportUnsupported:
		return textResult(Unsupported, call.Input, "reason")
	}
	return Result{}, fmt.Sprintf("There is no tool %q.", call.Name)
}

// maxText is the number of characters a question or a reason may have.
const maxText = 1000

// textResult reads the input of a tool that takes one non-empty text.
func textResult(kind Kind, input json.RawMessage, key string) (Result, string) {
	var values map[string]string
	err := noRepeatedKey(input)
	if err == nil {
		err = json.Unmarshal(input, &values)
	}
	text := strings.TrimSpace(values[key])
	if err != nil || len(values) != 1 || text == "" {
		return Result{}, fmt.Sprintf("The input must be an object with one non-empty string, %s.", key)
	}
	// The database takes no NUL, and the decoder writes U+FFFD for invalid UTF-8
	// and a lone surrogate.
	if strings.ContainsAny(text, "\x00\ufffd") {
		return Result{}, fmt.Sprintf("The %s holds an invalid character; write it again as plain text.", key)
	}
	if !visible.Any(text) {
		return Result{}, fmt.Sprintf("The %s shows nothing; write it in visible characters.", key)
	}
	if utf8.RuneCountInString(text) > maxText {
		return Result{}, fmt.Sprintf("The %s is too long: at most 1,000 characters.", key)
	}
	return Result{Kind: kind, Text: text}, ""
}
