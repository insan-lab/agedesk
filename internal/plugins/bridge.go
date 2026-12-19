package plugins

import (
	"context"
	"errors"
	"sync"

	"filippo.io/age/plugin"
)

// PromptKind identifies what the GUI must show.
type PromptKind string

const (
	// KindMessage: informational toast; no response expected.
	KindMessage PromptKind = "message"
	// KindSecret: masked input (PIN); respond with Value or Cancel.
	KindSecret PromptKind = "secret"
	// KindPublic: plain input; respond with Value or Cancel.
	KindPublic PromptKind = "public"
	// KindConfirm: Yes/No buttons (No may be empty = acknowledge only);
	// respond with Yes or Cancel.
	KindConfirm PromptKind = "confirm"
	// KindWaiting: the plugin has been silent for 5 s (e.g. waiting for a
	// touch); show a spinner with Cancel. No response expected.
	KindWaiting PromptKind = "waiting"
	// KindError: a request failed or was cancelled; Ref is the prompt it
	// belongs to (0 if none). Close any dialog for Ref.
	KindError PromptKind = "error"
)

// Prompt is sent to the GUI (e.g. as a Wails event). It never contains a
// secret: secrets only flow GUI → backend through Respond.
type Prompt struct {
	ID     uint64     `json:"id"`
	Kind   PromptKind `json:"kind"`
	Plugin string     `json:"plugin"`
	Text   string     `json:"text"`
	Yes    string     `json:"yes,omitempty"`
	No     string     `json:"no,omitempty"`
	Ref    uint64     `json:"ref,omitempty"`
}

// Response answers a KindSecret / KindPublic / KindConfirm prompt.
type Response struct {
	Value  string
	Yes    bool
	Cancel bool
}

// Bridge errors.
var (
	ErrCancelled     = errors.New("plugins: cancelled by the user")
	ErrUnknownPrompt = errors.New("plugins: no such pending prompt")
	ErrBridgeClosed  = errors.New("plugins: plugin prompts are closed")
)

// Bridge implements plugin.ClientUI on top of an emit callback (e.g.
// runtime.EventsEmit) and Respond calls coming back from the GUI. The
// blocking ClientUI callbacks run on the (Un)Wrap goroutine and wait for
// Respond, Cancel, CancelAll/Close or ctx.
type Bridge struct {
	ctx     context.Context
	emit    func(Prompt)
	mu      sync.Mutex
	next    uint64
	pending map[uint64]chan Response
	closed  bool
}

// NewBridge returns a bridge. emit must not block for long; it is called
// from plugin goroutines. A nil ctx means context.Background().
func NewBridge(ctx context.Context, emit func(Prompt)) *Bridge {
	if ctx == nil {
		ctx = context.Background()
	}
	return &Bridge{ctx: ctx, emit: emit, pending: map[uint64]chan Response{}}
}

func (b *Bridge) newID() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.next++
	return b.next
}

func (b *Bridge) send(p Prompt) {
	if b.emit != nil {
		b.emit(p)
	}
}

// ask emits p and waits for the answer.
func (b *Bridge) ask(p Prompt) (Response, error) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		b.send(Prompt{Kind: KindError, Plugin: p.Plugin, Text: ErrBridgeClosed.Error()})
		return Response{}, ErrBridgeClosed
	}
	b.next++
	p.ID = b.next
	ch := make(chan Response, 1)
	b.pending[p.ID] = ch
	b.mu.Unlock()

	b.send(p)
	var err error
	var r Response
	select {
	case r = <-ch:
		if r.Cancel {
			err = ErrCancelled
		}
	case <-b.ctx.Done():
		err = b.ctx.Err()
	}
	b.mu.Lock()
	delete(b.pending, p.ID)
	b.mu.Unlock()
	if err != nil {
		// The library discards callback errors, so surface them first (D-007).
		b.send(Prompt{ID: b.newID(), Kind: KindError, Plugin: p.Plugin, Text: err.Error(), Ref: p.ID})
		return Response{}, err
	}
	return r, nil
}

// Respond delivers the GUI's answer to prompt id.
func (b *Bridge) Respond(id uint64, r Response) error {
	b.mu.Lock()
	ch, ok := b.pending[id]
	if ok {
		delete(b.pending, id)
	}
	b.mu.Unlock()
	if !ok {
		return ErrUnknownPrompt
	}
	ch <- r
	return nil
}

// Cancel cancels prompt id.
func (b *Bridge) Cancel(id uint64) error { return b.Respond(id, Response{Cancel: true}) }

// CancelAll cancels every pending prompt (e.g. the user pressed Cancel on
// the progress dialog or the vault locked).
func (b *Bridge) CancelAll() {
	b.mu.Lock()
	chans := make([]chan Response, 0, len(b.pending))
	for id, ch := range b.pending {
		chans = append(chans, ch)
		delete(b.pending, id)
	}
	b.mu.Unlock()
	for _, ch := range chans {
		ch <- Response{Cancel: true}
	}
}

// Close cancels pending prompts and makes future prompts fail.
func (b *Bridge) Close() {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.CancelAll()
}

// Pending returns the number of prompts awaiting an answer.
func (b *Bridge) Pending() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.pending)
}

// ClientUI returns the plugin.ClientUI to pass to plugin.NewIdentity /
// plugin.NewRecipient.
func (b *Bridge) ClientUI() *plugin.ClientUI {
	return &plugin.ClientUI{
		DisplayMessage: func(name, message string) error {
			b.send(Prompt{ID: b.newID(), Kind: KindMessage, Plugin: name, Text: message})
			return nil
		},
		RequestValue: func(name, prompt string, secret bool) (string, error) {
			k := KindPublic
			if secret {
				k = KindSecret
			}
			r, err := b.ask(Prompt{Kind: k, Plugin: name, Text: prompt})
			if err != nil {
				return "", err
			}
			return r.Value, nil
		},
		Confirm: func(name, prompt, yes, no string) (bool, error) {
			r, err := b.ask(Prompt{Kind: KindConfirm, Plugin: name, Text: prompt, Yes: yes, No: no})
			if err != nil {
				return false, err
			}
			return r.Yes, nil
		},
		WaitTimer: func(name string) {
			b.send(Prompt{ID: b.newID(), Kind: KindWaiting, Plugin: name})
		},
	}
}
