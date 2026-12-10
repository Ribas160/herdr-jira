package jira

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCleanJSON(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"plain text kept", `{"a":"hello","b":[1,true,null]}`, `{"a":"hello","b":[1,true,null]}`},
		{"escape sequence dropped", `{"a":"x\u001b]8;;http://evil\u001b\\y"}`, `{"a":"x]8;;http://evil\\y"}`},
		{"upper-case hex escape", `{"a":"\u001B[31mred"}`, `{"a":"[31mred"}`},
		{"short escapes", `{"a":"a\bb\fc\rd\ne\tf\"g\\h\/i"}`, `{"a":"abcd\ne\tf\"g\\h\/i"}`},
		{"C1 escape and raw", "{\"a\":\"x\\u009by\u009bz\u007f\"}", `{"a":"xyz"}`},
		{"keys cleaned too", `{"k\u0007ey":"v"}`, `{"key":"v"}`},
		{"other unicode kept", `{"a":"é é 🎉 🎉"}`, `{"a":"é é 🎉 🎉"}`},
		{"escaped backslash before u", `{"a":"\\u001b"}`, `{"a":"\\u001b"}`},
		{"truncated escape kept", `{"a":"\u00`, `{"a":"\u00`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(cleanJSON([]byte(tt.raw))); got != tt.want {
				t.Errorf("cleanJSON(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestDoStripsControlCharacters(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"fields":{"summary":"Fix\u001b_Gf=100;AAAA\u001b\\ login","description":{"type":"doc","content":[{"type":"text","text":"\u009b2J"}]}}}`)
	})

	var out struct {
		Fields struct {
			Summary     string          `json:"summary"`
			Description json.RawMessage `json:"description"`
		} `json:"fields"`
	}

	if err := client.do(context.Background(), http.MethodGet, "/issue/SHOP-1", nil, nil, &out); err != nil {
		t.Fatalf("do() error = %v", err)
	}

	if out.Fields.Summary != `Fix_Gf=100;AAAA\ login` {
		t.Errorf("summary = %q", out.Fields.Summary)
	}

	if strings.Contains(string(out.Fields.Description), `\u009b`) {
		t.Errorf("description = %s, want no control escapes", out.Fields.Description)
	}
}

func TestAPIErrorStripsControlCharacters(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"errorMessages":["bad\u001b[2J input"],"errors":{"field":"no\u0007pe"}}`)
	})

	err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, nil)

	var apiErr *APIError

	if !errors.As(err, &apiErr) {
		t.Fatalf("do() error = %v, want *APIError", err)
	}

	if apiErr.Messages[0] != "bad[2J input" || apiErr.FieldErrors["field"] != "nope" {
		t.Errorf("APIError = %+v", apiErr)
	}
}

func TestDoLimitsResponseSize(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"a":"`)
		io.WriteString(w, strings.Repeat("x", responseLimit))
		io.WriteString(w, `"}`)
	})

	var out map[string]any

	err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, &out)

	if err == nil || !strings.Contains(err.Error(), "decode jira response") {
		t.Fatalf("do() error = %v, want a decode error for a truncated body", err)
	}
}
