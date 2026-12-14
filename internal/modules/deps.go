// Package modules holds what every feature module is constructed with.
// Modules depend on these (injected) rather than building their own clients.
package modules

import (
	"github.com/kiwileaf/pandawan-hms/internal/config"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type Deps struct {
	Store  *store.Store
	Events events.Publisher
	Config config.Config
}
