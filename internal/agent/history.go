package agent

import (
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/openai/openai-go/v4"

	"github.com/guided-traffic/quader/internal/errs"
)

// Message is one message of a conversation in the chat completion form (R-AGENT-002): the browser keeps the history and sends it with
// every turn; the server keeps none (R-AGENT-007).
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall is a call of a tool an assistant message asked for.
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

// FunctionCall is a tool call's name and its arguments, a JSON object as text.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// maxMessages bounds a history (Q-AGENT-17), beside the request body's 1 MiB; one message holds at most MaxToolCalls tool calls, as many
// as a turn runs of one and so hands the browser.
const maxMessages = 500

// A tool call's id and its tool's name are bounded as the document bounds them (AgentToolCall): a turn hands the browser no call past
// them, so the next turn takes what this one wrote.
const (
	maxCallID   = 256
	maxToolName = 64
)

// CheckHistory holds the history of a turn to R-AGENT-002: at least one message, the roles user, assistant and tool only (a system
// message is refused: the instructions are the server's), a user message with text, a tool message naming the call it answers, an
// assistant's tool calls with an id and a name, and the last message the user's or a tool's. A fault is refused at its message's
// pointer. The history is untrusted (R-AGENT-006): what it claims changes what the model reads, never what a tool may do.
func CheckHistory(msgs []Message) error {
	switch {
	case len(msgs) == 0:
		return badMessage("/messages", "holds at least the user's question")
	case len(msgs) > maxMessages:
		return badMessage("/messages", "holds at most "+strconv.Itoa(maxMessages)+" messages; start a new conversation")
	}
	for i, m := range msgs {
		p := "/messages/" + strconv.Itoa(i)
		switch m.Role {
		case "user":
			if m.Content == "" {
				return badMessage(p+"/content", "a user message has text")
			}
		case "tool":
			if m.ToolCallID == "" {
				return badMessage(p+"/tool_call_id", "a tool message names the call it answers")
			}
		case "assistant":
			if len(m.ToolCalls) > MaxToolCalls {
				return badMessage(p+"/tool_calls", "at most "+strconv.Itoa(MaxToolCalls)+" tool calls")
			}
			for j, c := range m.ToolCalls {
				if c.ID == "" || c.Function.Name == "" || (c.Type != "" && c.Type != "function") {
					return badMessage(p+"/tool_calls/"+strconv.Itoa(j), "a tool call has an id, the type function and a name")
				}
			}
		case "system", "developer":
			return badMessage(p+"/role", "the instructions are the server's: a history holds the roles user, assistant and tool only")
		default:
			return badMessage(p+"/role", "is user, assistant or tool")
		}
		if (m.Role != "assistant" && len(m.ToolCalls) > 0) || (m.Role != "tool" && m.ToolCallID != "") {
			return badMessage(p, "tool_calls belong to an assistant message and tool_call_id to a tool message")
		}
	}
	if last := msgs[len(msgs)-1].Role; last == "assistant" {
		return badMessage("/messages/"+strconv.Itoa(len(msgs)-1), "the last message is the user's or a tool's")
	}
	return nil
}

func badMessage(pointer, detail string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "The conversation is not one a turn takes.",
		errs.WithFields(errs.InvalidValue(pointer, errs.ReasonSyntax, detail)))
}

// withView is the history as the model reads it in this turn: the view's block before the text of the last user message (R-AGENT-002,
// Q-AGENT-58). The block is the user's report, so it stands in the user's message, not in the server's instructions; the history the
// browser keeps never holds it, so an earlier view does not stay in the conversation. A history without a user message, or an empty
// block, is returned as it is.
func withView(msgs []Message, block string) []Message {
	if block == "" {
		return msgs
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			out := append([]Message(nil), msgs...)
			out[i].Content = block + "\n\n" + msgs[i].Content
			return out
		}
	}
	return msgs
}

// params converts a checked history into the chat completion's messages.
func params(msgs []Message) []openai.ChatCompletionMessageParamUnion {
	out := make([]openai.ChatCompletionMessageParamUnion, 0, len(msgs))
	for _, m := range msgs {
		switch m.Role {
		case "user":
			out = append(out, openai.UserMessage(m.Content))
		case "tool":
			out = append(out, openai.ToolMessage(m.Content, m.ToolCallID))
		case "assistant":
			out = append(out, assistantParam(m))
		}
	}
	return out
}

func assistantParam(m Message) openai.ChatCompletionMessageParamUnion {
	a := openai.ChatCompletionAssistantMessageParam{}
	if m.Content != "" || len(m.ToolCalls) == 0 {
		a.Content.OfString = openai.String(m.Content)
	}
	for _, c := range m.ToolCalls {
		a.ToolCalls = append(a.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
			OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
				ID: c.ID, Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: c.Function.Name, Arguments: c.Function.Arguments},
			},
		})
	}
	return openai.ChatCompletionMessageParamUnion{OfAssistant: &a}
}

// identified gives each call the endpoint sent without an id, or with one longer than maxCallID, one of Quader's: its answer, an
// action's from the browser too, names it.
func identified(calls []openai.ChatCompletionMessageToolCallUnion) {
	for i := range calls {
		if calls[i].ID == "" || len(calls[i].ID) > maxCallID {
			calls[i].ID = "call_" + uuid.NewString()
		}
	}
}

// inHistory reports whether the call i of a model's message is one the history holds, with its answer: one of the first MaxToolCalls that
// has a name a tool can have. The next turn takes no other (Q-AGENT-8850).
func inHistory(i int, c openai.ChatCompletionMessageToolCallUnion) bool {
	return i < MaxToolCalls && c.Function.Name != "" && len(c.Function.Name) <= maxToolName
}

// assistantOf is the history's form of the model's message: its text and the tool calls inHistory names.
func assistantOf(m openai.ChatCompletionMessage) Message {
	out := Message{Role: "assistant", Content: m.Content}
	for i, c := range m.ToolCalls {
		if !inHistory(i, c) {
			continue
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: c.ID, Type: "function", Function: FunctionCall{Name: c.Function.Name, Arguments: c.Function.Arguments}})
	}
	return out
}

// toolMessage is a tool's result as the history holds it.
func toolMessage(id, content string) Message {
	return Message{Role: "tool", ToolCallID: id, Content: content}
}

// cut bounds a tool's result to max bytes for the model (R-AGENT-003), at a rune boundary, with a line that says so.
func cut(s string, max int) string {
	if len(s) <= max {
		return s
	}
	end := max
	for end > 0 && end < len(s) && s[end]&0xC0 == 0x80 {
		end--
	}
	return s[:end] + fmt.Sprintf("\n[Quader cut this result at %d of its %d bytes.]", end, len(s))
}
