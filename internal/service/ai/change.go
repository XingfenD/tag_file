package ai

// SubscribeChange registers one listener for "task or suggestion state changed".
// The channel is buffered with room for exactly one signal and receives a
// non-blocking send per mutation, so a burst of changes coalesces into one
// wake-up: the subscriber's job is to re-read the current state, not to count
// events. The returned cancel removes the subscription and must be called when
// the listener goes away (an SSE connection closing); calling it twice is safe.
func (s *Service) SubscribeChange() (<-chan struct{}, func()) {
	return s.changeBus.Subscribe()
}

// notifyChange pokes every subscriber. Like notifyWake, the send never blocks:
// a full buffer already means "there is a change you have not looked at", so no
// mutation is ever delayed by a slow or stalled listener.
func (s *Service) notifyChange() {
	s.changeBus.Publish()
}