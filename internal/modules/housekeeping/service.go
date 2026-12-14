package housekeeping

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/hoteltime"
	"github.com/kiwileaf/pandawan-hms/internal/roomstate"
	"github.com/kiwileaf/pandawan-hms/internal/servicereq"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

const maxNoteLen = 500

// Service holds the housekeeping rules.
type Service struct {
	st  *store.Store
	pub events.Publisher
	now func() time.Time
}

func NewService(st *store.Store, pub events.Publisher) *Service {
	return &Service{st: st, pub: pub, now: time.Now}
}

// Scope selects which requests List returns.
type Scope string

const (
	ScopeOpen  Scope = "open"
	ScopeToday Scope = "today"
)

func (s *Service) List(ctx context.Context, scope Scope) ([]ServiceRequest, error) {
	switch scope {
	case ScopeOpen, "":
		return listOpen(ctx, s.st.DB)
	case ScopeToday:
		from, to := hoteltime.DayBoundsUTC(s.now())
		return listCreatedBetween(ctx, s.st.DB, from, to)
	}
	return nil, errors.Join(domain.ErrInvalid, errors.New("scope must be open or today"))
}

// NewRequest is the POST body.
type NewRequest struct {
	RoomID  *int64 `json:"roomId"`
	TableID *int64 `json:"tableId"`
	Type    string `json:"type"`
	Note    string `json:"note"`
}

// Create raises a request once per idempotency key; created=false on a repeat.
func (s *Service) Create(ctx context.Context, key string, in NewRequest) (ServiceRequest, bool, error) {
	if utf8.RuneCountInString(in.Note) > maxNoteLen {
		return ServiceRequest{}, false, fmt.Errorf("%w: note too long (max %d)", domain.ErrInvalid, maxNoteLen)
	}
	var (
		sr      ServiceRequest
		created bool
	)
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		if err := validateTarget(ctx, tx, in); err != nil {
			return err
		}
		id, c, err := servicereq.Create(ctx, tx, servicereq.New{
			IdempotencyKey: "staff:" + key, RoomID: in.RoomID, TableID: in.TableID, Type: in.Type, Note: in.Note,
		})
		if err != nil {
			return err
		}
		created = c
		sr, err = getRequest(ctx, tx, id)
		return err
	})
	if err != nil {
		return ServiceRequest{}, false, err
	}
	if created {
		servicereq.Publish(s.pub, sr.ID)
	}
	return sr, created, nil
}

func validateTarget(ctx context.Context, q store.Querier, in NewRequest) error {
	if in.RoomID != nil {
		if ok, err := roomExists(ctx, q, *in.RoomID); err != nil || !ok {
			return orInvalid(err, "unknown roomId")
		}
	}
	if in.TableID != nil {
		if ok, err := tableExists(ctx, q, *in.TableID); err != nil || !ok {
			return orInvalid(err, "unknown tableId")
		}
	}
	return nil
}

func orInvalid(err error, msg string) error {
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: %s", domain.ErrInvalid, msg)
}

// Transition is the PATCH body.
type Transition struct {
	From       domain.RequestStatus `json:"from"`
	To         domain.RequestStatus `json:"to"`
	AssignedTo *int64               `json:"assignedTo"`
}

// Transition moves a request with compare-and-set. A finished checkout_clean
// also turns its room dirty→vacant in the same transaction.
func (s *Service) Transition(ctx context.Context, id int64, caller domain.Staff, in Transition) (ServiceRequest, error) {
	if !domain.CanTransition(domain.RequestTransitions, in.From, in.To) {
		return ServiceRequest{}, fmt.Errorf("%w: cannot move request from %q to %q", domain.ErrInvalid, in.From, in.To)
	}
	assignee := in.AssignedTo
	if assignee == nil && in.To == domain.RequestInProgress {
		assignee = &caller.ID
	}
	var (
		sr          ServiceRequest
		roomChanged bool
	)
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		cur, err := getRequest(ctx, tx, id)
		if err != nil {
			return err
		}
		if assignee != nil {
			if ok, err := activeStaffExists(ctx, tx, *assignee); err != nil || !ok {
				return orInvalid(err, "assignedTo is not an active staff member")
			}
		}
		if err := setStatus(ctx, tx, id, in.From, in.To, assignee); err != nil {
			return fmt.Errorf("%w: request is no longer %s", err, in.From)
		}
		if cur.Type == "checkout_clean" && in.To == domain.RequestDone && cur.RoomID != nil {
			err := roomstate.SetStatus(ctx, tx, *cur.RoomID, domain.RoomDirty, domain.RoomVacant)
			switch {
			case err == nil:
				roomChanged = true
			case !errors.Is(err, domain.ErrConflict): // room already cleaned/marked: fine
				return err
			}
		}
		sr, err = getRequest(ctx, tx, id)
		return err
	})
	if err != nil {
		return ServiceRequest{}, err
	}
	s.pub.Publish(events.Event{Topic: events.TopicRequests, Type: "request.status", Data: sr})
	if roomChanged {
		roomstate.Publish(s.pub, *sr.RoomID, domain.RoomVacant)
	}
	return sr, nil
}
