// Package events is an in-process pub/sub used to push live updates
// (new KOT, order status, service requests, room status) to the app via SSE.
package events

import (
	"sync"
)

// Topics. The app subscribes to one or more of these.
const (
	TopicOrders   = "orders"
	TopicRequests = "requests"
	TopicRooms    = "rooms"
)

type Event struct {
	Topic string `json:"topic"`
	Type  string `json:"type"` // e.g. "order.created", "order.status", "room.status"
	Data  any    `json:"data"`
}

// Publisher is what services depend on (small interface; fake it in tests).
type Publisher interface {
	Publish(e Event)
}

type Broker struct {
	mu   sync.RWMutex
	subs map[chan Event]map[string]bool
}

func NewBroker() *Broker { return &Broker{subs: map[chan Event]map[string]bool{}} }

func (b *Broker) Subscribe(topics []string) chan Event {
	ch := make(chan Event, 32)
	set := map[string]bool{}
	for _, t := range topics {
		set[t] = true
	}
	b.mu.Lock()
	b.subs[ch] = set
	b.mu.Unlock()
	return ch
}

func (b *Broker) Unsubscribe(ch chan Event) {
	b.mu.Lock()
	delete(b.subs, ch)
	b.mu.Unlock()
	close(ch)
}

func (b *Broker) Publish(e Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch, topics := range b.subs {
		if len(topics) > 0 && !topics[e.Topic] {
			continue
		}
		select {
		case ch <- e:
		default: // slow subscriber: drop; clients re-fetch on reconnect
		}
	}
}

// Nop is a Publisher that discards events (tests).
type Nop struct{}

func (Nop) Publish(Event) {}
