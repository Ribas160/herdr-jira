package jira

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
)

func TestTransitionsRequestShape(t *testing.T) {
	client, log := serveFixture(t, "transitions.json")

	if _, err := client.Transitions(context.Background(), "SHOP-1182"); err != nil {
		t.Fatalf("Transitions() error = %v", err)
	}

	request := onlyRequest(t, log)

	if request.method != http.MethodGet || request.path != "/rest/api/3/issue/SHOP-1182/transitions" {
		t.Errorf("request = %s %s", request.method, request.path)
	}

	if got := request.query.Get("expand"); got != "transitions.fields" {
		t.Errorf("expand = %q, want transitions.fields", got)
	}
}

func TestTransitionsClassifyFields(t *testing.T) {
	client, _ := serveFixture(t, "transitions.json")

	transitions, err := client.Transitions(context.Background(), "SHOP-1182")

	if err != nil {
		t.Fatalf("Transitions() error = %v", err)
	}

	want := []Transition{
		{ID: "11", Name: "Start progress", To: Status{Name: "In Progress", Category: CategoryProgress}},
		{ID: "21", Name: "Back to backlog", To: Status{Name: "Backlog", Category: CategoryTodo}},
		{
			ID:   "31",
			Name: "Resolve",
			To:   Status{Name: "Done", Category: CategoryDone},
			Fields: []Field{
				{Key: "resolution", Name: "Resolution", Required: true, Kind: FieldChoice, Schema: Schema{Type: "resolution", System: "resolution"}, Allowed: []Option{{ID: "10000", Label: "Done"}, {ID: "10001", Label: "Won't Do"}}},
				{Key: "customfield_10050", Name: "Release notes", Kind: FieldRichText, Schema: Schema{Type: "string", Custom: customFieldTypes + "textarea"}},
			},
		},
		{
			ID:   "41",
			Name: "Close",
			To:   Status{Name: "Closed", Category: CategoryDone},
			Fields: []Field{
				{Key: "resolution", Name: "Resolution", Required: true, HasDefault: true, Kind: FieldChoice, Schema: Schema{Type: "resolution", System: "resolution"}, Allowed: []Option{{ID: "10000", Label: "Done"}}},
			},
		},
		{
			ID:   "51",
			Name: "Send to review",
			To:   Status{Name: "In Review", Category: CategoryProgress},
			Fields: []Field{
				{Key: "customfield_10060", Name: "Review link", Required: true, Kind: FieldText, Schema: Schema{Type: "string", Custom: customFieldTypes + "textfield"}},
				{Key: "customfield_10061", Name: "Test notes", Required: true, Kind: FieldRichText, Schema: Schema{Type: "string", Custom: customFieldTypes + "textarea"}},
				{Key: "customfield_10062", Name: "Review type", Required: true, Kind: FieldChoice, Schema: Schema{Type: "option", Custom: customFieldTypes + "select"}, Allowed: []Option{{ID: "10200", Label: "Code"}, {ID: "10201", Label: "Design"}}},
				{Key: "environment", Name: "Environment", Kind: FieldRichText, Schema: Schema{Type: "string", System: "environment"}},
				{Key: "priority", Name: "Priority", HasDefault: true, Kind: FieldChoice, Schema: Schema{Type: "priority", System: "priority"}, Allowed: []Option{{ID: "2", Label: "High"}, {ID: "3", Label: "Medium"}}},
			},
		},
		{
			ID:   "61",
			Name: "Escalate",
			To:   Status{Name: "Escalated", Category: CategoryProgress},
			Fields: []Field{
				{Key: "customfield_10070", Name: "Affected areas", Required: true, Kind: FieldUnsupported, Schema: Schema{Type: "array", Items: "option", Custom: customFieldTypes + "multiselect"}},
				{Key: "customfield_10071", Name: "Escalation owner", Required: true, Kind: FieldUnsupported, Schema: Schema{Type: "user", Custom: customFieldTypes + "userpicker"}},
				{Key: "duedate", Name: "Due date", Required: true, Kind: FieldUnsupported, Schema: Schema{Type: "date", System: "duedate"}},
				{Key: "customfield_10072", Name: "Region", Required: true, Kind: FieldUnsupported, Schema: Schema{Type: "option-with-child", Custom: customFieldTypes + "cascadingselect"}},
				{Key: "customfield_10073", Name: "Approvals", Required: true, Kind: FieldUnsupported, Schema: Schema{Type: "sd-approvals", Custom: "com.atlassian.servicedesk.approvals-plugin:sd-approvals"}},
				{Key: "customfield_10074", Name: "Severity", Required: true, Kind: FieldUnsupported, Schema: Schema{Type: "option", Custom: customFieldTypes + "radiobuttons"}},
			},
		},
	}

	if !reflect.DeepEqual(transitions, want) {
		t.Errorf("transitions =\n%+v\nwant\n%+v", transitions, want)
	}
}

func TestFieldKindFromSchema(t *testing.T) {
	tests := []struct {
		name   string
		schema string
		want   FieldKind
	}{
		{name: "resolution", schema: `{"type":"resolution","system":"resolution"}`, want: FieldChoice},
		{name: "priority", schema: `{"type":"priority","system":"priority"}`, want: FieldChoice},
		{name: "select", schema: `{"type":"option","custom":"com.atlassian.jira.plugin.system.customfieldtypes:select"}`, want: FieldChoice},
		{name: "radio", schema: `{"type":"option","custom":"com.atlassian.jira.plugin.system.customfieldtypes:radiobuttons"}`, want: FieldChoice},
		{name: "textfield", schema: `{"type":"string","custom":"com.atlassian.jira.plugin.system.customfieldtypes:textfield"}`, want: FieldText},
		{name: "textarea", schema: `{"type":"string","custom":"com.atlassian.jira.plugin.system.customfieldtypes:textarea"}`, want: FieldRichText},
		{name: "description", schema: `{"type":"string","system":"description"}`, want: FieldRichText},
		{name: "environment", schema: `{"type":"string","system":"environment"}`, want: FieldRichText},
		{name: "summary", schema: `{"type":"string","system":"summary"}`, want: FieldUnsupported},
		{name: "url", schema: `{"type":"string","custom":"com.atlassian.jira.plugin.system.customfieldtypes:url"}`, want: FieldUnsupported},
		{name: "multi-select", schema: `{"type":"array","items":"option","custom":"com.atlassian.jira.plugin.system.customfieldtypes:multiselect"}`, want: FieldUnsupported},
		{name: "labels", schema: `{"type":"array","items":"string","system":"labels"}`, want: FieldUnsupported},
		{name: "versions", schema: `{"type":"array","items":"version","system":"fixVersions"}`, want: FieldUnsupported},
		{name: "components", schema: `{"type":"array","items":"component","system":"components"}`, want: FieldUnsupported},
		{name: "user", schema: `{"type":"user","system":"assignee"}`, want: FieldUnsupported},
		{name: "date", schema: `{"type":"date","system":"duedate"}`, want: FieldUnsupported},
		{name: "datetime", schema: `{"type":"datetime","custom":"com.atlassian.jira.plugin.system.customfieldtypes:datetime"}`, want: FieldUnsupported},
		{name: "number", schema: `{"type":"number","custom":"com.atlassian.jira.plugin.system.customfieldtypes:float"}`, want: FieldUnsupported},
		{name: "cascading", schema: `{"type":"option-with-child","custom":"com.atlassian.jira.plugin.system.customfieldtypes:cascadingselect"}`, want: FieldUnsupported},
		{name: "unknown", schema: `{"type":"any","custom":"com.example.plugin:widget"}`, want: FieldUnsupported},
		{name: "no schema", schema: `{}`, want: FieldUnsupported},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"transitions":[{"id":"1","name":"Go","to":{"name":"Done"},"fields":{"f":{"required":true,"name":"F","schema":` + tt.schema + `,"allowedValues":[{"id":"9","name":"Nine"}]}}}]}`
			client, _ := newFixtureClient(t, func(int, capturedRequest) []byte {
				return []byte(body)
			})

			transitions, err := client.Transitions(context.Background(), "SHOP-1")

			if err != nil {
				t.Fatalf("Transitions() error = %v", err)
			}

			if got := transitions[0].Fields[0].Kind; got != tt.want {
				t.Errorf("kind = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTransitionsChoiceWithoutValuesIsUnsupported(t *testing.T) {
	body := `{"transitions":[{"id":"1","name":"Go","to":{"name":"Done"},"fields":{"resolution":{"required":true,"name":"Resolution","schema":{"type":"resolution","system":"resolution"}}}}]}`
	client, _ := newFixtureClient(t, func(int, capturedRequest) []byte {
		return []byte(body)
	})

	transitions, err := client.Transitions(context.Background(), "SHOP-1")

	if err != nil {
		t.Fatalf("Transitions() error = %v", err)
	}

	if field := transitions[0].Fields[0]; field.Kind != FieldUnsupported || field.Allowed != nil {
		t.Errorf("field = %+v, want unsupported without options", field)
	}
}

func TestTransitionsMalformedFields(t *testing.T) {
	bodies := []string{
		`{"transitions":[{"id":"1","name":"Go","to":{"name":"Done"},"fields":["resolution"]}]}`,
		`{"transitions":[{"id":"1","name":"Go","to":{"name":"Done"},"fields":{"resolution":"set"}}]}`,
		`{"transitions":[{"id":"1","name":"Go","to":{"name":"Done"},"fields":{"resolution":`,
	}

	for _, body := range bodies {
		client, _ := newFixtureClient(t, func(int, capturedRequest) []byte {
			return []byte(body)
		})

		if _, err := client.Transitions(context.Background(), "SHOP-1"); err == nil {
			t.Errorf("Transitions(%s) error = nil, want a decode error", body)
		}
	}
}

func TestTransitionsNullFields(t *testing.T) {
	client, _ := newFixtureClient(t, func(int, capturedRequest) []byte {
		return []byte(`{"transitions":[{"id":"1","name":"Go","to":{"name":"Done"},"fields":null}]}`)
	})

	transitions, err := client.Transitions(context.Background(), "SHOP-1")

	if err != nil {
		t.Fatalf("Transitions() error = %v", err)
	}

	if len(transitions) != 1 || transitions[0].Fields != nil {
		t.Errorf("transitions = %+v, want one without fields", transitions)
	}
}

func TestFieldNeedsValue(t *testing.T) {
	tests := []struct {
		field Field
		want  bool
	}{
		{field: Field{Required: true}, want: true},
		{field: Field{Required: true, HasDefault: true}, want: false},
		{field: Field{}, want: false},
		{field: Field{HasDefault: true}, want: false},
	}

	for _, tt := range tests {
		if got := tt.field.NeedsValue(); got != tt.want {
			t.Errorf("%+v.NeedsValue() = %v, want %v", tt.field, got, tt.want)
		}
	}
}

func TestDoTransitionBodies(t *testing.T) {
	tests := []struct {
		name    string
		values  []FieldValue
		comment string
		want    string
	}{
		{
			name: "no fields and no comment",
			want: `{"transition":{"id":"31"}}`,
		},
		{
			name:   "resolution choice",
			values: []FieldValue{{Key: "resolution", Kind: FieldChoice, Value: "10000"}},
			want:   `{"transition":{"id":"31"},"fields":{"resolution":{"id":"10000"}}}`,
		},
		{
			name: "select, textfield and textarea",
			values: []FieldValue{
				{Key: "customfield_10062", Kind: FieldChoice, Value: "10201"},
				{Key: "customfield_10060", Kind: FieldText, Value: "https://review.example.com/42"},
				{Key: "customfield_10061", Kind: FieldRichText, Value: "Checked on staging\n\nAll green"},
			},
			want: `{"transition":{"id":"31"},"fields":{` +
				`"customfield_10060":"https://review.example.com/42",` +
				`"customfield_10061":{"type":"doc","version":1,"content":[` +
				`{"type":"paragraph","content":[{"type":"text","text":"Checked on staging"}]},` +
				`{"type":"paragraph"},` +
				`{"type":"paragraph","content":[{"type":"text","text":"All green"}]}]},` +
				`"customfield_10062":{"id":"10201"}}}`,
		},
		{
			name:    "comment as ADF",
			comment: "Done in the last deploy\r\nThanks",
			want: `{"transition":{"id":"31"},"update":{"comment":[{"add":{"body":{"type":"doc","version":1,"content":[` +
				`{"type":"paragraph","content":[{"type":"text","text":"Done in the last deploy"}]},` +
				`{"type":"paragraph","content":[{"type":"text","text":"Thanks"}]}]}}}]}}`,
		},
		{
			name:    "blank comment and blank values are skipped",
			values:  []FieldValue{{Key: "resolution", Kind: FieldChoice}, {Key: "customfield_10060", Kind: FieldText, Value: "  "}},
			comment: " \n\t",
			want:    `{"transition":{"id":"31"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, log := newNoContentClient(t)

			if err := client.DoTransition(context.Background(), "SHOP-1182", "31", tt.values, tt.comment); err != nil {
				t.Fatalf("DoTransition() error = %v", err)
			}

			request := onlyRequest(t, log)

			if request.method != http.MethodPost || request.path != "/rest/api/3/issue/SHOP-1182/transitions" {
				t.Errorf("request = %s %s", request.method, request.path)
			}

			if got, want := decodeBody(t, request.body), decodeBody(t, []byte(tt.want)); !reflect.DeepEqual(got, want) {
				t.Errorf("body = %s\nwant %s", request.body, tt.want)
			}
		})
	}
}

func TestDoTransitionRejectsUnsupportedValue(t *testing.T) {
	client, log := newNoContentClient(t)

	values := []FieldValue{{Key: "duedate", Kind: FieldUnsupported, Value: "2026-12-31"}}
	err := client.DoTransition(context.Background(), "SHOP-1182", "61", values, "")

	if err == nil {
		t.Fatal("DoTransition() error = nil, want an unsupported field error")
	}

	if len(log.all()) != 0 {
		t.Errorf("requests = %d, want none", len(log.all()))
	}
}

func TestDoTransitionFieldErrors(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"errorMessages":[],"errors":{"resolution":"Resolution is required.","customfield_10060":"Review link must be a URL."}}`)
	})

	err := client.DoTransition(context.Background(), "SHOP-1182", "31", nil, "")

	var apiErr *APIError

	if !errors.As(err, &apiErr) {
		t.Fatalf("DoTransition() error = %v, want *APIError", err)
	}

	want := map[string]string{"resolution": "Resolution is required.", "customfield_10060": "Review link must be a URL."}

	if apiErr.Status != http.StatusBadRequest || !reflect.DeepEqual(apiErr.FieldErrors, want) {
		t.Errorf("APIError = %+v, want 400 with %v", apiErr, want)
	}

	assertNoSecrets(t, err)
}

func newNoContentClient(t *testing.T) (*Client, *requestLog) {
	t.Helper()

	log := &requestLog{}
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		log.add(capturedRequest{method: r.Method, path: r.URL.Path, query: r.URL.Query(), auth: r.Header.Get("Authorization"), body: body})
		w.WriteHeader(http.StatusNoContent)
	})

	return client, log
}
