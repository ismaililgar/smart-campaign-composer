package composer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"campaign-composer/internal/calendar"
	"campaign-composer/internal/content"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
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
// first rule that segment accepts is final, except for one that takes a reading
// nobody was asked about: it goes back once, before the marketer has answered
// anything. If nothing better comes, it is the result, and Differences says so.
// answers are those the marketer has given about this brief, in order.
func Compose(ctx context.Context, client llm.Client, brief string, today calendar.Date, answers ...Answer) (Result, error) {
	// The brief goes in as one string of a JSON object, apart from the instructions.
	message := map[string]any{
		"today":  fmt.Sprintf("%04d-%02d-%02d", today.Year, today.Month, today.Day),
		"source": "typed by the marketer",
		"brief":  brief,
	}
	addClarifications(message, answers)
	first, err := json.Marshal(message)
	if err != nil {
		return Result{}, fmt.Errorf("brief: %w", err)
	}
	messages := []llm.Message{{Text: string(first)}}
	var open *Result // the rule that went back
	for range maxSteps {
		response, err := client.Respond(ctx, llm.Request{
			System: system, Tools: slices.Clone(tools), Messages: slices.Clone(messages), MaxTokens: maxTokens,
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
			result, wrong := run(response.Calls[0], written(brief, answers))
			if wrong == "" {
				if open != nil || len(answers) > 0 || len(readings(brief, result.Rule)) == 0 {
					return result, nil
				}
				open, wrong = &result, askReading
			}
			messages = append(messages, refuse(response.Calls, wrong))
		default:
			messages = append(messages, refuse(response.Calls, "Call exactly one tool; none of these was run."))
		}
	}
	if open != nil {
		return *open, nil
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

// run runs one call; texts are what the marketer wrote. wrong is what goes back
// to the LLM if the call gave no result.
func run(call llm.ToolCall, texts []string) (result Result, wrong string) {
	switch call.Name {
	case ProposeSegment:
		return proposal(call.Input, texts)
	case AskClarification:
		return readQuestions(call.Input, texts)
	case ReportUnsupported:
		return readUnsupported(call.Input, texts)
	}
	return Result{}, fmt.Sprintf("There is no tool %q.", call.Name)
}

// proposal reads a rule and what stands beside it, and reports all that is wrong.
func proposal(input json.RawMessage, texts []string) (Result, string) {
	rule, found := ParseRule(input)
	result := Result{Kind: Rule, Rule: rule}
	readSettings(input, texts, &result, (*problems)(&found))
	if len(found) == 0 {
		return result, ""
	}
	wrong, err := json.Marshal(found)
	if err != nil {
		return Result{}, "The rule is invalid."
	}
	return Result{}, string(wrong)
}
