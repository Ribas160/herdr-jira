package ui

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const customTypes = "com.atlassian.jira.plugin.system.customfieldtypes:"

var (
	toDoStatus      = jira.Status{Name: "To Do", Category: jira.CategoryTodo}
	blockedStatus   = jira.Status{Name: "Blocked", Category: jira.CategoryTodo}
	reviewStatus    = jira.Status{Name: "In Review", Category: jira.CategoryProgress}
	qaStatus        = jira.Status{Name: "QA", Category: jira.CategoryProgress}
	doneStatus      = jira.Status{Name: "Done", Category: jira.CategoryDone}
	cancelledStatus = jira.Status{Name: "Cancelled", Category: jira.CategoryDone}
)

func resolutionField() jira.Field {
	return jira.Field{
		Key:      "resolution",
		Name:     "Resolution",
		Required: true,
		Kind:     jira.FieldChoice,
		Schema:   jira.Schema{Type: "resolution", System: "resolution"},
		Allowed: []jira.Option{
			{ID: "10000", Label: "Done"},
			{ID: "10001", Label: "Won't Do"},
			{ID: "10002", Label: "Duplicate"},
			{ID: "10003", Label: "Cannot Reproduce"},
		},
	}
}

func cancellationField() jira.Field {
	return jira.Field{
		Key:      "customfield_10072",
		Name:     "Cancellation reason",
		Required: true,
		Kind:     jira.FieldUnsupported,
		Schema:   jira.Schema{Type: "option-with-child", Custom: customTypes + "cascadingselect"},
	}
}

func sampleTransitions() []jira.Transition {
	return []jira.Transition{
		{ID: "11", Name: "Back to To Do", To: toDoStatus},
		{ID: "21", Name: "Block", To: blockedStatus},
		{ID: "31", Name: "Send to review", To: reviewStatus},
		{ID: "41", Name: "Ready for QA", To: qaStatus},
		{ID: "51", Name: "Done", To: doneStatus, Fields: []jira.Field{resolutionField()}},
		{ID: "61", Name: "Cancel", To: cancelledStatus, Fields: []jira.Field{cancellationField()}},
	}
}

func transitionClient(transitions ...jira.Transition) *fakeJira {
	client := sampleClient(sampleRows)
	client.transitions = map[string][]jira.Transition{"SHOP-1182": transitions}

	return client
}

func newTransitionHarness(t *testing.T, transitions ...jira.Transition) *harness {
	t.Helper()

	if len(transitions) == 0 {
		transitions = sampleTransitions()
	}

	h := newHarness(t, transitionClient(transitions...))
	h.startLoaded()

	return h
}

func (h *harness) openTransitions() {
	h.t.Helper()
	h.settle(h.press("t"))

	if h.model.transition == nil || !h.model.transition.loaded {
		h.t.Fatalf("transitions not loaded after t: %+v", h.model.transition)
	}
}

func (h *harness) pick(name string) {
	h.t.Helper()

	for i, tr := range h.model.transition.items {
		if tr.Name == name {
			h.model.transition.cursor = i
			h.settle(h.press("enter"))

			return
		}
	}

	h.t.Fatalf("no transition %q", name)
}

func (h *harness) moveCursorTo(name string) {
	h.t.Helper()

	for _, tr := range h.model.transition.items {
		if tr.Name == name {
			return
		}

		h.press("down")
	}

	h.t.Fatalf("no transition %q", name)
}

func TestTransitionGolden(t *testing.T) {
	apiErr := &jira.APIError{
		Status:      400,
		Messages:    []string{"The resolution is not valid for this workflow."},
		FieldErrors: map[string]string{"resolution": "Resolution is required."},
	}

	textFields := jira.Transition{ID: "31", Name: "Send to review", To: reviewStatus, Fields: []jira.Field{
		{Key: "customfield_10060", Name: "Review link", Required: true, Kind: jira.FieldText},
		{Key: "customfield_10061", Name: "Test notes", Required: true, Kind: jira.FieldRichText},
	}}

	tests := []struct {
		name        string
		transitions []jira.Transition
		keys        []string
		pick        string
		cursor      string
		errs        []error
	}{
		{name: "picker"},
		{name: "needs_browser", cursor: "Cancel"},
		{name: "fields_form", pick: "Done"},
		{name: "fields_form_validation", pick: "Done", keys: []string{"ctrl+s"}},
		{name: "fields_form_chosen", pick: "Done", keys: []string{"down", "space", "tab", "S", "h", "i", "p"}},
		{name: "fields_form_api_error", pick: "Done", keys: []string{"space", "ctrl+s"}, errs: []error{apiErr}},
		{name: "fields_form_text", transitions: []jira.Transition{textFields}, pick: "Send to review", keys: []string{"P", "R", "tab", "ctrl+s"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTransitionHarness(t, tt.transitions...)
			h.client.moveErrs = tt.errs
			h.firePreview()
			h.openTransitions()

			if tt.cursor != "" {
				h.moveCursorTo(tt.cursor)
			}

			if tt.pick != "" {
				h.pick(tt.pick)
			}

			for _, key := range tt.keys {
				h.settle(h.press(key))
			}

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestTransitionPickerTexts(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()

	requireContains(t, viewText(h.model),
		"Change status · SHOP-1182",
		"now ● In Progress",
		"▸ Back to To Do",
		"→  ● In Review",
		"asks for Resolution",
		"needs fields in Jira ↗",
		"↑↓ move · enter apply · esc cancel",
	)

	if got := h.client.calls[len(h.client.calls)-1]; got != "transitions" {
		t.Fatalf("last call %q, want transitions", got)
	}
}

func TestTransitionLoadError(t *testing.T) {
	h := newTransitionHarness(t)
	h.client.transErr = jira.ErrTimeout
	h.settle(h.press("t"))

	requireContains(t, viewText(h.model), "✗ Couldn't load transitions: Jira did not answer within 15s", "(acme.atlassian.net)")
}

func TestApplyTransitionWithoutFields(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	searches := len(h.client.searches)
	h.pick("Send to review")

	want := []moveCall{{key: "SHOP-1182", id: "31"}}

	if !reflect.DeepEqual(h.client.moves, want) {
		t.Fatalf("moves = %+v, want %+v", h.client.moves, want)
	}

	if h.model.transition != nil {
		t.Fatal("overlay still open after the move")
	}

	if h.model.toast.text != "✓ SHOP-1182 → In Review" || h.model.toast.kind != toastSuccess {
		t.Fatalf("toast = %+v", h.model.toast)
	}

	if len(h.client.searches) != searches+1 {
		t.Fatalf("searches = %d, want a refresh after the move", len(h.client.searches))
	}
}

func TestMovedRowShowsTargetStatus(t *testing.T) {
	h := newTransitionHarness(t)
	h.client.searchErr = errors.New("offline")
	h.openTransitions()
	h.pick("Send to review")

	if got := h.model.list.issues[0].Status; got != reviewStatus {
		t.Fatalf("row status = %+v, want %+v", got, reviewStatus)
	}
}

func TestRequiredFieldWithDefaultSkipsForm(t *testing.T) {
	withDefault := resolutionField()
	withDefault.HasDefault = true
	h := newTransitionHarness(t, jira.Transition{ID: "71", Name: "Close", To: doneStatus, Fields: []jira.Field{withDefault}})
	h.openTransitions()
	h.pick("Close")

	if len(h.client.moves) != 1 || h.model.transition != nil {
		t.Fatalf("moves = %+v, overlay %+v; want a direct move", h.client.moves, h.model.transition)
	}
}

func TestFormValidation(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	h.pick("Done")

	if h.model.transition.form == nil {
		t.Fatal("form not open for a required field")
	}

	h.settle(h.press("ctrl+s"))

	if len(h.client.moves) != 0 {
		t.Fatalf("moves = %+v, want none without a resolution", h.client.moves)
	}

	requireContains(t, viewText(h.model), "Done · SHOP-1182", "● In Progress → ● Done", "Resolution *", "Pick a resolution")
}

func TestFormSendsChoiceAndComment(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	h.pick("Done")
	h.settle(h.press("down"))
	h.settle(h.press("space"))
	h.settle(h.press("tab"))
	h.typeText("Merged and deployed")
	h.settle(h.press("ctrl+s"))

	want := []moveCall{{
		key:     "SHOP-1182",
		id:      "51",
		values:  []jira.FieldValue{{Key: "resolution", Kind: jira.FieldChoice, Value: "10001"}},
		comment: "Merged and deployed",
	}}

	if !reflect.DeepEqual(h.client.moves, want) {
		t.Fatalf("moves = %+v, want %+v", h.client.moves, want)
	}

	if want := "✓ SHOP-1182 → Done · resolution Won't Do · hidden by the status filter"; h.model.toast.text != want {
		t.Fatalf("toast = %q, want %q", h.model.toast.text, want)
	}
}

func TestFormSendsTextFields(t *testing.T) {
	fields := []jira.Field{
		{Key: "customfield_10060", Name: "Review link", Required: true, Kind: jira.FieldText},
		{Key: "customfield_10061", Name: "Test notes", Required: true, Kind: jira.FieldRichText},
		{Key: "environment", Name: "Environment", Kind: jira.FieldRichText},
	}
	h := newTransitionHarness(t, jira.Transition{ID: "31", Name: "Send to review", To: reviewStatus, Fields: fields})
	h.openTransitions()
	h.pick("Send to review")
	h.settle(h.press("ctrl+s"))

	requireContains(t, viewText(h.model), "Fill in review link", "Fill in test notes")

	h.typeText("q1")
	h.settle(h.press("tab"))
	h.typeText("ok")
	h.settle(h.press("enter"))
	h.typeText("done")
	h.settle(h.press("ctrl+s"))

	want := []jira.FieldValue{
		{Key: "customfield_10060", Kind: jira.FieldText, Value: "q1"},
		{Key: "customfield_10061", Kind: jira.FieldRichText, Value: "ok\ndone"},
	}

	if len(h.client.moves) != 1 || !reflect.DeepEqual(h.client.moves[0].values, want) || h.client.moves[0].comment != "" {
		t.Fatalf("moves = %+v, want values %+v", h.client.moves, want)
	}
}

func TestFormEscReturnsToPicker(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	h.pick("Done")
	h.settle(h.press("esc"))

	if h.model.transition == nil || h.model.transition.form != nil {
		t.Fatalf("transition = %+v, want the picker", h.model.transition)
	}

	if tr, _ := h.model.transition.selected(); tr.Name != "Done" {
		t.Fatalf("cursor on %q, want Done", tr.Name)
	}

	h.settle(h.press("esc"))

	if h.model.transition != nil {
		t.Fatal("esc in the picker did not close it")
	}
}

func TestFormKeepsTypedKeys(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	h.pick("Done")
	h.settle(h.press("tab"))
	h.typeText("q r t")

	if got := h.model.transition.form.comment.Value(); got != "q r t" {
		t.Fatalf("comment = %q, want typed keys", got)
	}
}

func TestUnsupportedFieldsOpenBrowser(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	h.moveCursorTo("Cancel")

	requireContains(t, viewText(h.model),
		"Cancel needs fields only Jira can edit: Cancellation reason (cascading",
		"select).",
		"enter opens SHOP-1182 in the browser",
	)

	h.settle(h.press("enter"))

	if want := []string{"https://acme.atlassian.net/browse/SHOP-1182"}; !reflect.DeepEqual(h.opener.browsed, want) {
		t.Fatalf("browsed = %v, want %v", h.opener.browsed, want)
	}

	if len(h.client.moves) != 0 || h.model.transition != nil {
		t.Fatalf("moves = %+v, overlay %+v; want the browser only", h.client.moves, h.model.transition)
	}

	if h.model.toast.text != "↗ SHOP-1182 opened in the browser" {
		t.Fatalf("toast = %q", h.model.toast.text)
	}
}

func TestBrowserFailureToast(t *testing.T) {
	h := newTransitionHarness(t)
	h.opener.browserErr = errors.New("open failed")
	h.openTransitions()
	h.pick("Cancel")

	if want := "✗ Couldn't open SHOP-1182: open failed"; h.model.toast.text != want || h.model.toast.kind != toastError {
		t.Fatalf("toast = %+v, want %q", h.model.toast, want)
	}
}

func TestAPIErrorStaysInOverlay(t *testing.T) {
	h := newTransitionHarness(t)
	h.client.moveErrs = []error{&jira.APIError{Status: 400, FieldErrors: map[string]string{"resolution": "Resolution is required."}}}
	h.openTransitions()
	h.pick("Done")
	h.settle(h.press("space"))
	h.settle(h.press("ctrl+s"))

	if h.model.transition == nil || h.model.transition.form == nil {
		t.Fatal("form closed after an API error")
	}

	requireContains(t, viewText(h.model), "✗ Resolution: Resolution is required.")

	h.settle(h.press("ctrl+s"))

	if len(h.client.moves) != 2 || h.model.transition != nil {
		t.Fatalf("moves = %d, overlay %+v; want the retry to succeed", len(h.client.moves), h.model.transition)
	}
}

func TestAPIErrorInPicker(t *testing.T) {
	h := newTransitionHarness(t)
	h.client.moveErrs = []error{&jira.APIError{Status: 409, Messages: []string{"Issue is being edited."}}}
	h.openTransitions()
	h.pick("Block")

	if h.model.transition == nil {
		t.Fatal("overlay closed after an API error")
	}

	requireContains(t, viewText(h.model), "✗ Issue is being edited.")
}

func TestKeysIgnoredWhileApplying(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	h.model.transition.cursor = 1
	h.press("enter")
	h.press("esc")

	if h.model.transition == nil || !h.model.transition.applying {
		t.Fatalf("transition = %+v, want applying", h.model.transition)
	}
}

func TestHiddenByFilterToast(t *testing.T) {
	tests := []struct {
		name     string
		statuses []string
		pick     string
		want     string
	}{
		{name: "default filter, open target", pick: "Ready for QA", want: "✓ SHOP-1182 → QA"},
		{name: "explicit list without target", statuses: []string{"In Progress"}, pick: "Ready for QA", want: "✓ SHOP-1182 → QA · hidden by the status filter"},
		{name: "explicit list with target", statuses: []string{"In Progress", "QA"}, pick: "Ready for QA", want: "✓ SHOP-1182 → QA"},
		{name: "any status", statuses: []string{}, pick: "Ready for QA", want: "✓ SHOP-1182 → QA"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTransitionHarness(t)
			h.model.filter.Statuses = tt.statuses
			h.openTransitions()
			h.pick(tt.pick)

			if h.model.toast.text != tt.want {
				t.Fatalf("toast = %q, want %q", h.model.toast.text, tt.want)
			}
		})
	}
}

func TestHiddenByStatusFilter(t *testing.T) {
	tests := []struct {
		statuses []string
		to       jira.Status
		want     bool
	}{
		{statuses: nil, to: doneStatus, want: true},
		{statuses: nil, to: reviewStatus, want: false},
		{statuses: []string{}, to: doneStatus, want: false},
		{statuses: []string{"Done"}, to: doneStatus, want: false},
		{statuses: []string{"To Do"}, to: reviewStatus, want: true},
	}

	for _, tt := range tests {
		if got := hiddenByStatusFilter(tt.statuses, tt.to); got != tt.want {
			t.Errorf("hiddenByStatusFilter(%v, %v) = %v, want %v", tt.statuses, tt.to.Name, got, tt.want)
		}
	}
}

func TestTransitionFromDetailRefetches(t *testing.T) {
	client := transitionClient(sampleTransitions()...)
	h := newDetailHarness(t, client, images.Preview, 40)
	h.open()
	issues := len(client.issues)
	h.openTransitions()

	requireContains(t, viewText(h.model), "Change status · SHOP-1182", "now ● In Progress")

	h.pick("Send to review")

	if h.model.screen != screenDetail || h.model.transition != nil {
		t.Fatalf("screen %v, overlay %+v; want the detail without overlay", h.model.screen, h.model.transition)
	}

	if len(client.issues) != issues+1 {
		t.Fatalf("issue fetches = %d, want a refetch after the move", len(client.issues)-issues)
	}

	if h.model.detail.row.Status != reviewStatus {
		t.Fatalf("detail status = %+v, want %+v", h.model.detail.row.Status, reviewStatus)
	}
}

func TestStaleTransitionsDropped(t *testing.T) {
	h := newTransitionHarness(t)
	h.settle(h.press("t"))
	h.settle(h.press("esc"))
	h.model.handleTransitions(response[transitionsResult]{value: transitionsResult{key: "SHOP-1182", items: sampleTransitions()}})

	if h.model.transition != nil {
		t.Fatal("a late transitions response reopened the overlay")
	}
}

func TestFieldTypeLabel(t *testing.T) {
	tests := []struct {
		schema jira.Schema
		want   string
	}{
		{schema: jira.Schema{Type: "option-with-child"}, want: "cascading select"},
		{schema: jira.Schema{Type: "array", Items: "option"}, want: "multi-select"},
		{schema: jira.Schema{Type: "array", Items: "string", System: "labels"}, want: "labels"},
		{schema: jira.Schema{Type: "array", Items: "version"}, want: "versions"},
		{schema: jira.Schema{Type: "array", Items: "json"}, want: "list"},
		{schema: jira.Schema{Type: "user"}, want: "user"},
		{schema: jira.Schema{Type: "date"}, want: "date"},
		{schema: jira.Schema{Type: "datetime"}, want: "date and time"},
		{schema: jira.Schema{Type: "number"}, want: "number"},
		{schema: jira.Schema{Type: "sd-approvals"}, want: "sd approvals"},
		{schema: jira.Schema{}, want: "unknown"},
	}

	for _, tt := range tests {
		if got := fieldTypeLabel(tt.schema); got != tt.want {
			t.Errorf("fieldTypeLabel(%+v) = %q, want %q", tt.schema, got, tt.want)
		}
	}
}

func TestTransitionFooterHints(t *testing.T) {
	h := newTransitionHarness(t)
	h.openTransitions()
	h.pick("Done")

	if got := lastLine(viewText(h.model)); !strings.HasPrefix(got, "tab field · ↑↓ option · space choose · ctrl+s apply · esc back") {
		t.Fatalf("hints = %q", got)
	}
}

func TestMoveTimeoutShownInOverlay(t *testing.T) {
	h := newTransitionHarness(t)
	h.client.moveErrs = []error{jira.ErrTimeout}
	h.openTransitions()
	h.pick("Block")

	if h.model.transition == nil || h.model.transition.applying {
		t.Fatalf("transition = %+v, want the overlay open and no longer applying", h.model.transition)
	}

	requireContains(t, viewText(h.model), "✗ Jira did not answer within 15s")
}

func TestMoveFailureAfterOverlayClosedShowsToast(t *testing.T) {
	h := newTransitionHarness(t)
	h.client.moveErrs = []error{jira.ErrNetwork}
	h.openTransitions()
	h.model.transition.cursor = 1
	pending := h.press("enter")

	h.followLink(LinkRequest{URL: shopURL})
	h.settle(pending)

	if h.model.transition != nil {
		t.Fatalf("transition = %+v, want the overlay closed by the link", h.model.transition)
	}

	requireContains(t, viewText(h.model), "✗ Couldn't change the status of SHOP-1182: ")
}
