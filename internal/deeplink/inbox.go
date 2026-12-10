package deeplink

import "sync"

// Inbox holds the latest link until the frontend takes it. A link can come
// before the window has loaded (the launcher was started by the link) or
// while the frontend cannot navigate (onboarding, an update, a locked page),
// so it is kept rather than only emitted, and a newer link replaces an older
// one that was not taken yet.
//
// A link of the server is not the launcher's: Deliver hands it to lip
// (HandToLip) and keeps it only when that fails, so that the frontend can tell
// the user to install lip.
type Inbox struct {
	mu      sync.Mutex
	pending *Request
	notify  func(Request)
	// handOff hands a link of the server on; nil is HandToLip.
	handOff func(Request) error
}

// HandOff hands r to lip when it is a link of the server, and reports
// whether it did. A link of the client, or one that lip could not take, is
// the launcher's.
func (b *Inbox) HandOff(r Request) bool {
	if !r.IsServer() {
		return false
	}
	b.mu.Lock()
	handOff := b.handOff
	b.mu.Unlock()
	if handOff == nil {
		handOff = HandToLip
	}
	return handOff(r) == nil
}

// SetNotify sets the function Deliver calls after storing a link, typically
// one that emits EventOpen to the frontend.
func (b *Inbox) SetNotify(notify func(Request)) {
	b.mu.Lock()
	b.notify = notify
	b.mu.Unlock()
}

// Deliver hands r to lip when it is a link of the server (HandOff);
// otherwise, or when that fails, it stores r as the pending link and
// notifies.
func (b *Inbox) Deliver(r Request) {
	if b.HandOff(r) {
		return
	}
	b.mu.Lock()
	b.pending = &r
	notify := b.notify
	b.mu.Unlock()
	if notify != nil {
		notify(r)
	}
}

// DeliverRaw parses raw and delivers it when it is valid.
func (b *Inbox) DeliverRaw(raw string) (Request, error) {
	r, err := Parse(raw)
	if err != nil {
		return Request{}, err
	}
	b.Deliver(r)
	return r, nil
}

// Take returns the pending link and clears it; nil when there is none.
func (b *Inbox) Take() *Request {
	b.mu.Lock()
	defer b.mu.Unlock()
	r := b.pending
	b.pending = nil
	return r
}

// Default is the launcher's inbox.
var Default = &Inbox{}
