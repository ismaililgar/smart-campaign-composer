package eval_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/db/dbtest"
	"campaign-composer/internal/eval"
	"campaign-composer/internal/llm"
	"campaign-composer/internal/segment"
)

// planted is a model that says what the test planted: steps in turn for the
// segment, then texts in turn, the last of each again and again.
type planted struct {
	steps, texts []any // llm.Response or error
	segments     []llm.Request
	contents     []llm.Request
}

func (p *planted) Respond(_ context.Context, r llm.Request) (llm.Response, error) {
	list, asked := p.steps, &p.segments
	if r.Output != nil {
		list, asked = p.texts, &p.contents
	}
	*asked = append(*asked, r)
	switch answer := list[min(len(*asked), len(list))-1].(type) {
	case error:
		return llm.Response{}, answer
	default:
		return answer.(llm.Response), nil
	}
}

func tool(name string, input any) llm.Response {
	data, err := json.Marshal(input)
	if err != nil {
		panic(err)
	}
	return llm.Response{Calls: []llm.ToolCall{{ID: "1", Name: name, Input: data}}}
}

type object = map[string]any

type node struct {
	fields   object
	children []node
}

func all(children ...node) node  { return node{object{"connective": "and"}, children} }
func some(children ...node) node { return node{object{"connective": "or"}, children} }

// is is a condition; more are keys and values such as "number", 3.
func is(field, operator string, more ...any) node {
	n := node{fields: object{"field": field, "operator": operator}}
	for i := 0; i < len(more); i += 2 {
		n.fields[more[i].(string)] = more[i+1]
	}
	return n
}

func in(cities ...string) node { return is("city", "in", "cities", cities) }

// proposes is the call for the rule of root; beside are channels, language, tone.
func proposes(root node, beside ...any) llm.Response {
	var items []object
	var add func(n node, parent any)
	add = func(n node, parent any) {
		id := fmt.Sprintf("n%d", len(items))
		n.fields["id"], n.fields["parent"] = id, parent
		items = append(items, n.fields)
		for _, child := range n.children {
			add(child, id)
		}
	}
	add(root, nil)
	input := object{"everyone": false, "items": items}
	for i := 0; i < len(beside); i += 2 {
		input[beside[i].(string)] = beside[i+1]
	}
	return tool(composer.ProposeSegment, input)
}

func everyone(beside ...any) llm.Response {
	input := object{"everyone": true, "items": []object{}}
	for i := 0; i < len(beside); i += 2 {
		input[beside[i].(string)] = beside[i+1]
	}
	return tool(composer.ProposeSegment, input)
}

func question(kind, phrase string, options ...string) llm.Response {
	return tool(composer.AskClarification, object{"questions": []object{{"kind": kind, "phrase": phrase, "options": options}}})
}

func unsupported(phrase string) llm.Response {
	return tool(composer.ReportUnsupported, object{"phrase": phrase})
}

func texts(sms, subject, body string) llm.Response {
	data, _ := json.Marshal(object{"sms": sms, "subject": subject, "body": body})
	return llm.Response{Text: string(data)}
}

// smsOnly and emailOnly answer for one channel.
func smsOnly(s string) llm.Response {
	data, _ := json.Marshal(object{"sms": s})
	return llm.Response{Text: string(data)}
}

func emailOnly(s string) llm.Response {
	data, _ := json.Marshal(object{"subject": s, "body": s})
	return llm.Response{Text: string(data)}
}

func find(t *testing.T, name string) eval.Case {
	t.Helper()
	for _, c := range eval.Cases {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("there is no case %q", name)
	return eval.Case{}
}

// goodTexts are right for the case.
func goodTexts(c eval.Case) llm.Response {
	s := "Merhaba {{first_name}}, sizi bekliyoruz."
	for _, p := range c.Percent {
		s += " %" + p + " indirim."
	}
	switch {
	case c.Channels == nil:
		return texts(s, "Merhaba", s)
	case c.Channels.SMS:
		return smsOnly(s)
	}
	return emailOnly(s)
}

func selector(t *testing.T) eval.Selected {
	t.Helper()
	pool := dbtest.New(t)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	s, err := eval.NewSelector(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}
	return s.Names
}

func measure(t *testing.T, selected eval.Selected, c eval.Case, p *planted) eval.Outcome {
	t.Helper()
	o, err := eval.Measure(context.Background(), p, selected, c)
	if err != nil {
		t.Fatalf("%s: %v", c.Name, err)
	}
	return o
}

// wrongParts names the parts something is wrong with, each once, in order.
func wrongParts(o eval.Outcome) string {
	var parts []string
	for _, part := range []string{eval.Segment, eval.Behavior, eval.Content} {
		for _, f := range o.Wrong {
			if f.Part == part {
				parts = append(parts, part)
				break
			}
		}
	}
	return strings.Join(parts, " ")
}

func textsOf(sms, subject, body string) content.Texts {
	return content.Texts{SMS: sms, Subject: subject, Body: body}
}

type segmentRule = segment.Rule
