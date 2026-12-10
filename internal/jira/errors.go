package jira

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

var (
	ErrNoToken      = errors.New("jira token not found")
	ErrEmptyToken   = errors.New("empty jira token: nothing stored")
	ErrUnauthorized = errors.New("jira token rejected")
	ErrForbidden    = errors.New("jira access forbidden")
	ErrNotFound     = errors.New("jira resource not found")
	ErrRateLimited  = errors.New("jira rate limit")
	ErrTimeout      = errors.New("jira request timed out")
	ErrNetwork      = errors.New("can't reach jira")
	ErrTooLarge     = errors.New("attachment exceeds the download limit")
)

var statusKinds = map[int]error{
	http.StatusUnauthorized:    ErrUnauthorized,
	http.StatusForbidden:       ErrForbidden,
	http.StatusNotFound:        ErrNotFound,
	http.StatusTooManyRequests: ErrRateLimited,
}

type APIError struct {
	Status      int
	Messages    []string
	FieldErrors map[string]string
}

func (e *APIError) Error() string {
	details := e.Details(nil)

	if len(details) == 0 {
		return fmt.Sprintf("jira returned %d %s", e.Status, http.StatusText(e.Status))
	}

	return strings.Join(details, "; ")
}

func (e *APIError) Is(target error) bool {
	kind, ok := statusKinds[e.Status]

	return ok && kind == target
}

func (e *APIError) Details(fieldName func(key string) string) []string {
	details := slices.Clone(e.Messages)
	fields := make([]string, 0, len(e.FieldErrors))

	for field := range e.FieldErrors {
		fields = append(fields, field)
	}

	slices.Sort(fields)

	for _, field := range fields {
		details = append(details, nameOf(field, fieldName)+": "+e.FieldErrors[field])
	}

	return details
}

func nameOf(field string, fieldName func(key string) string) string {
	if fieldName == nil {
		return field
	}

	return fieldName(field)
}

type errorBody struct {
	ErrorMessages []string          `json:"errorMessages"`
	Errors        map[string]string `json:"errors"`
}
