// Package live streams events.Broker events to the app over Server-Sent Events.
//
//	GET /api/live?topics=orders,requests,rooms&token=<staff token>
//
// Each message is `data: {"topic":..,"type":..,"data":..}\n\n`. On reconnect
// the app must re-fetch lists (events are not replayed).
package live

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
)

type Module struct{ b *events.Broker }

func NewModule(b *events.Broker) *Module { return &Module{b: b} }

func (m *Module) Register(r *httpapi.Router) {
	r.StaffURLToken("GET /api/live", m.stream)
}

func (m *Module) stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	var topics []string
	if t := r.URL.Query().Get("topics"); t != "" {
		topics = strings.Split(t, ",")
	}
	ch := m.b.Subscribe(topics)
	defer m.b.Unsubscribe(ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case e := <-ch:
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}
