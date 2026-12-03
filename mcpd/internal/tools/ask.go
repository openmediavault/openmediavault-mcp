package tools

import (
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Option is one value the user can choose.
type Option struct {
	Value       string `json:"value"`
	Description string `json:"description"`
}

// Choose is returned by a handler that needs the user to pick a value for an
// argument that was omitted, e.g.
//
//	if in.ID == "" {
//		return nil, Choose("id", "Which log do you want to see?", logs)
//	}
//
// Clients that support elicitation (MCP 2026-07-28 multi round-trip) show a
// selection to the user and call the tool again with the chosen value filled
// in. All other clients get an error that lists the valid values, so the LLM
// can ask in the chat. No state is kept between the calls.
func Choose(argument, message string, options []Option) error {
	return &choice{argument, message, options}
}

type choice struct {
	argument string
	message  string
	options  []Option
}

func (c *choice) Error() string {
	values := make([]string, len(c.options))
	for i, o := range c.options {
		values[i] = fmt.Sprintf("%s (%s)", o.Value, o.Description)
	}
	return fmt.Sprintf("missing argument %q. Ask the user which value to use and call the tool again. Valid values: %s",
		c.argument, strings.Join(values, ", "))
}

// elicitation is the question for the client: a form with one selection.
func (c *choice) elicitation() *mcp.ElicitParams {
	var options []any
	for _, o := range c.options {
		options = append(options, map[string]any{"const": o.Value, "title": o.Description})
	}
	return &mcp.ElicitParams{
		Message: c.message,
		RequestedSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{c.argument: map[string]any{"type": "string", "oneOf": options}},
			"required":   []string{c.argument},
		},
	}
}

// answerKey identifies the elicitation in the input requests and responses.
const answerKey = "answer"

// answer returns the arguments chosen by the user, if the client answered the
// elicitation of a previous call.
func answer(req *mcp.CallToolRequest) (map[string]any, error) {
	response, ok := req.Params.InputResponses[answerKey].(*mcp.ElicitResult)
	if !ok {
		return nil, nil
	}
	if response.Action != "accept" {
		return nil, fmt.Errorf("the user did not make a choice")
	}
	return response.Content, nil
}

// canElicit tells whether the client can show a form to the user.
func canElicit(req *mcp.CallToolRequest) bool {
	caps := req.ClientCapabilities()
	return caps != nil && caps.Elicitation != nil
}
