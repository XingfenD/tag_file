// Package eventbus is a minimal publish/coalesce broadcast: every subscriber
// owns one buffer-1 signal channel, a Publish does a non-blocking send to each,
// and bursts therefore collapse into a single pending wake-up. The contract is
// "go re-read the state", not "here is event N", so a slow or stalled listener
// can never delay a publisher. The zero value is ready to use.
package eventbus

import "sync"

// Bus holds the live subscriber set.
type Bus struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
}

// Subscribe registers one listener and returns its signal channel plus an
// idempotent cancel to call when the listener goes away.
func (b *Bus) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	if b.subs == nil {
		b.subs = make(map[chan struct{}]struct{})
	}
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.subs, ch)
		b.mu.Unlock()
	}
}

// Publish pokes every subscriber. Each send is non-blocking: a full buffer
// already means "there is something you have not looked at", so no publish is
// ever delayed by a slow listener.
func (b *Bus) Publish() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
