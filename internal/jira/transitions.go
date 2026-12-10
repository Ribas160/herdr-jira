package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

type FieldKind int

const (
	FieldUnsupported FieldKind = iota
	FieldChoice
	FieldText
	FieldRichText
)

const customFieldTypes = "com.atlassian.jira.plugin.system.customfieldtypes:"

var (
	choiceSystemFields   = []string{"resolution", "priority"}
	richTextSystemFields = []string{"description", "environment"}
)

type Option struct {
	ID    string
	Label string
}

type Schema struct {
	Type   string `json:"type"`
	Items  string `json:"items"`
	System string `json:"system"`
	Custom string `json:"custom"`
}

type Field struct {
	Key        string
	Name       string
	Required   bool
	HasDefault bool
	Kind       FieldKind
	Schema     Schema
	Allowed    []Option
}

type Transition struct {
	ID     string
	Name   string
	To     Status
	Fields []Field
}

type FieldValue struct {
	Key   string
	Kind  FieldKind
	Value string
}

type transitionsJSON struct {
	Transitions []transitionJSON `json:"transitions"`
}

type transitionJSON struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	To          statusJSON      `json:"to"`
	IsAvailable *bool           `json:"isAvailable"`
	Fields      transitionField `json:"fields"`
}

type transitionField []Field

type fieldMetaJSON struct {
	Name            string       `json:"name"`
	Required        bool         `json:"required"`
	HasDefaultValue bool         `json:"hasDefaultValue"`
	Schema          Schema       `json:"schema"`
	AllowedValues   []optionJSON `json:"allowedValues"`
}

type optionJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type transitionRequest struct {
	Transition struct {
		ID string `json:"id"`
	} `json:"transition"`
	Fields map[string]any `json:"fields,omitempty"`
	Update *updateJSON    `json:"update,omitempty"`
}

type updateJSON struct {
	Comment []commentAddJSON `json:"comment"`
}

type commentAddJSON struct {
	Add struct {
		Body adfNode `json:"body"`
	} `json:"add"`
}

type adfNode struct {
	Type    string    `json:"type"`
	Version int       `json:"version,omitempty"`
	Text    string    `json:"text,omitempty"`
	Content []adfNode `json:"content,omitempty"`
}

type choiceJSON struct {
	ID string `json:"id"`
}

func (f Field) NeedsValue() bool {
	return f.Required && !f.HasDefault
}

func (c *Client) Transitions(ctx context.Context, key string) ([]Transition, error) {
	query := url.Values{"expand": {"transitions.fields"}}

	var decoded transitionsJSON

	if err := c.do(ctx, http.MethodGet, issuePath(key)+"/transitions", query, nil, &decoded); err != nil {
		return nil, err
	}

	return decoded.transitions(), nil
}

func (c *Client) DoTransition(ctx context.Context, key, id string, values []FieldValue, comment string) error {
	request, err := newTransitionRequest(id, values, comment)

	if err != nil {
		return err
	}

	return c.do(ctx, http.MethodPost, issuePath(key)+"/transitions", nil, request, nil)
}

func (r transitionsJSON) transitions() []Transition {
	transitions := make([]Transition, 0, len(r.Transitions))

	for _, transition := range r.Transitions {
		if transition.IsAvailable != nil && !*transition.IsAvailable {
			continue
		}

		transitions = append(transitions, Transition{
			ID:     transition.ID,
			Name:   transition.Name,
			To:     transition.To.status(),
			Fields: transition.Fields,
		})
	}

	return transitions
}

func (t *transitionField) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()

	if err != nil || token == nil {
		return err
	}

	if token != json.Delim('{') {
		return fmt.Errorf("transition fields are %v, want an object", token)
	}

	for decoder.More() {
		field, err := decodeField(decoder)

		if err != nil {
			return err
		}

		*t = append(*t, field)
	}

	return nil
}

func decodeField(decoder *json.Decoder) (Field, error) {
	token, err := decoder.Token()

	if err != nil {
		return Field{}, err
	}

	key, ok := token.(string)

	if !ok {
		return Field{}, fmt.Errorf("transition field key %v is not a string", token)
	}

	var meta fieldMetaJSON

	if err := decoder.Decode(&meta); err != nil {
		return Field{}, err
	}

	return meta.field(key), nil
}

func (m fieldMetaJSON) field(key string) Field {
	field := Field{Key: key, Name: m.Name, Required: m.Required, HasDefault: m.HasDefaultValue, Kind: m.kind(), Schema: m.Schema}

	if field.Kind == FieldChoice {
		field.Allowed = options(m.AllowedValues)
	}

	return field
}

func (m fieldMetaJSON) kind() FieldKind {
	schema := m.Schema

	switch {
	case isChoice(schema.Type, schema.System):
		return choiceKind(m.AllowedValues)
	case schema.Type != "string":
		return FieldUnsupported
	case schema.Custom == customFieldTypes+"textfield":
		return FieldText
	case schema.Custom == customFieldTypes+"textarea" || slices.Contains(richTextSystemFields, schema.System):
		return FieldRichText
	default:
		return FieldUnsupported
	}
}

func isChoice(schemaType, system string) bool {
	return schemaType == "option" || slices.Contains(choiceSystemFields, system)
}

func choiceKind(allowed []optionJSON) FieldKind {
	if len(allowed) == 0 {
		return FieldUnsupported
	}

	return FieldChoice
}

func options(allowed []optionJSON) []Option {
	items := make([]Option, 0, len(allowed))

	for _, option := range allowed {
		label := option.Name

		if label == "" {
			label = option.Value
		}

		items = append(items, Option{ID: option.ID, Label: label})
	}

	return items
}

func newTransitionRequest(id string, values []FieldValue, comment string) (transitionRequest, error) {
	var request transitionRequest
	request.Transition.ID = id

	fields, err := fieldValues(values)

	if err != nil {
		return transitionRequest{}, err
	}

	request.Fields = fields

	if strings.TrimSpace(comment) != "" {
		var add commentAddJSON
		add.Add.Body = adfDocument(comment)
		request.Update = &updateJSON{Comment: []commentAddJSON{add}}
	}

	return request, nil
}

func fieldValues(values []FieldValue) (map[string]any, error) {
	fields := map[string]any{}

	for _, value := range values {
		if strings.TrimSpace(value.Value) == "" {
			continue
		}

		encoded, err := value.encode()

		if err != nil {
			return nil, err
		}

		fields[value.Key] = encoded
	}

	return fields, nil
}

func (v FieldValue) encode() (any, error) {
	switch v.Kind {
	case FieldChoice:
		return choiceJSON{ID: v.Value}, nil
	case FieldText:
		return v.Value, nil
	case FieldRichText:
		return adfDocument(v.Value), nil
	default:
		return nil, fmt.Errorf("field %s can only be set in Jira", v.Key)
	}
}

func adfDocument(text string) adfNode {
	normalized := strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	paragraphs := make([]adfNode, 0, len(lines))

	for _, line := range lines {
		paragraphs = append(paragraphs, adfParagraph(line))
	}

	return adfNode{Type: "doc", Version: 1, Content: paragraphs}
}

func adfParagraph(line string) adfNode {
	if line == "" {
		return adfNode{Type: "paragraph"}
	}

	return adfNode{Type: "paragraph", Content: []adfNode{{Type: "text", Text: line}}}
}
