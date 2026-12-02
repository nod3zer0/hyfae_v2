package network

// OnRelayListChanged registers a source-scoped relay-list notification.
// Invocation is after the value change and outside the view lock, so a listener
// may build a read plan or re-stand one socket without re-entering the view.
// Only the named author's list changes trigger it; dialing/query health is not
// promoted into spurious source replans.
func (v *NetworkView) OnRelayListChanged(fn func(author string)) (unregister func()) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.relayListHooks == nil {
		v.relayListHooks = make(map[int]func(string))
	}
	v.relayListHookSeq++
	id := v.relayListHookSeq
	v.relayListHooks[id] = fn
	return func() {
		v.mu.Lock()
		delete(v.relayListHooks, id)
		v.mu.Unlock()
	}
}

func (v *NetworkView) relayListChanged(author string) {
	v.mu.RLock()
	hooks := make([]func(string), 0, len(v.relayListHooks))
	for _, fn := range v.relayListHooks {
		hooks = append(hooks, fn)
	}
	v.mu.RUnlock()
	for _, fn := range hooks {
		fn(author)
	}
}
