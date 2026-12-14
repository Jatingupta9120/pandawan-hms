// Command server runs the Pandawan Resort HMS API.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/config"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/audit"
	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/modules/billing"
	"github.com/kiwileaf/pandawan-hms/internal/modules/booking"
	"github.com/kiwileaf/pandawan-hms/internal/modules/folio"
	"github.com/kiwileaf/pandawan-hms/internal/modules/frontdesk"
	"github.com/kiwileaf/pandawan-hms/internal/modules/guests"
	"github.com/kiwileaf/pandawan-hms/internal/modules/housekeeping"
	"github.com/kiwileaf/pandawan-hms/internal/modules/kitchen"
	"github.com/kiwileaf/pandawan-hms/internal/modules/live"
	"github.com/kiwileaf/pandawan-hms/internal/modules/portal"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

func main() {
	cfg := config.Load()
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	if cfg.SeedDemo {
		if err := seed.Run(context.Background(), st); err != nil {
			log.Fatal("seed: ", err)
		}
	}

	broker := events.NewBroker()
	authSvc := auth.New(st)
	router := &httpapi.Router{Mux: http.NewServeMux(), Auth: authSvc}

	deps := modules.Deps{Store: st, Events: broker, Config: cfg}

	router.Mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	// Module registry: add new modules here (one line each).
	modules := []httpapi.Module{
		auth.NewModule(authSvc),
		folio.NewModule(st),
		audit.NewModule(st),
		live.NewModule(broker),
		frontdesk.NewModule(deps),
		guests.NewModule(deps),
		portal.NewModule(deps),
		kitchen.NewModule(deps),
		housekeeping.NewModule(deps),
		billing.NewModule(deps),
		booking.NewModule(deps),
	}
	for _, m := range modules {
		m.Register(router)
	}

	srv := &http.Server{Addr: cfg.Addr, Handler: httpapi.CORS(router.Mux), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("Pandawan HMS listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
