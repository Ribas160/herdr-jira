package ui

import (
	"context"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

type slot string

const (
	slotConnect  slot = "connect"
	slotMe       slot = "me"
	slotList     slot = "list"
	slotMore     slot = "more"
	slotCount    slot = "count"
	slotProjects slot = "projects"
	slotStatuses slot = "statuses"
	slotFields   slot = "fields"
	slotPreview  slot = "preview"
	slotPeople   slot = "people"
	slotDetail   slot = "detail"
	slotComments slot = "comments"
	slotImage    slot = "image:"
	slotOpen     slot = "open:"
	slotMoves    slot = "transitions"
	slotMove     slot = "move"
)

type inflight struct {
	seq    int
	cancel context.CancelFunc
}

type requestTracker struct {
	base    context.Context
	lastSeq int
	active  map[slot]inflight
}

type response[T any] struct {
	slot  slot
	seq   int
	value T
	err   error
}

type trackedResponse interface {
	requestID() (slot, int)
}

func (r response[T]) requestID() (slot, int) {
	return r.slot, r.seq
}

func newRequestTracker(base context.Context) *requestTracker {
	return &requestTracker{base: base, active: map[slot]inflight{}}
}

func issue[T any](tracker *requestTracker, s slot, call func(context.Context) (T, error)) tea.Cmd {
	ctx, seq := tracker.start(s)

	return func() tea.Msg {
		value, err := call(ctx)

		return response[T]{slot: s, seq: seq, value: value, err: err}
	}
}

func (t *requestTracker) start(s slot) (context.Context, int) {
	t.cancel(s)

	ctx, cancel := context.WithCancel(t.base)
	t.lastSeq++
	t.active[s] = inflight{seq: t.lastSeq, cancel: cancel}

	return ctx, t.lastSeq
}

func (t *requestTracker) finish(s slot, seq int) bool {
	req, ok := t.active[s]

	if !ok || req.seq != seq {
		return false
	}

	req.cancel()
	delete(t.active, s)

	return true
}

func (t *requestTracker) cancel(s slot) {
	req, ok := t.active[s]

	if !ok {
		return
	}

	req.cancel()
	delete(t.active, s)
}

func (t *requestTracker) cancelPrefix(prefix slot) {
	for s := range t.active {
		if strings.HasPrefix(string(s), string(prefix)) {
			t.cancel(s)
		}
	}
}

func (t *requestTracker) busy(s slot) bool {
	_, ok := t.active[s]

	return ok
}

func (t *requestTracker) anyBusy() bool {
	return len(t.active) > 0
}

func (t *requestTracker) cancelAll() {
	for s := range t.active {
		t.cancel(s)
	}
}

type source[T any] struct {
	value  T
	loaded bool
	err    error
}

func (s *source[T]) apply(res response[T]) {
	if res.err != nil {
		s.err = res.err

		return
	}

	s.value = res.value
	s.loaded = true
	s.err = nil
}

type rateLimitWatch struct {
	mu    sync.Mutex
	until time.Time
}

func (w *rateLimitWatch) set(until time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.until = until
}

func (w *rateLimitWatch) remaining(now time.Time) time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.until.Sub(now)
}
