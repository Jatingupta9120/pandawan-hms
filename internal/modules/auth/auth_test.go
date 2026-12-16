package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	. "github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

func TestLoginThrottle(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := seed.Run(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	svc := New(st)
	r := &httpapi.Router{Mux: http.NewServeMux(), Auth: svc}
	NewModule(svc, "True-Client-IP").Register(r)
	login := func(ip, body string) int {
		req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(body))
		req.Header.Set("True-Client-IP", ip)
		w := httptest.NewRecorder()
		r.Mux.ServeHTTP(w, req)
		return w.Code
	}
	wrong, right := `{"staffId":1,"pin":"9999"}`, `{"staffId":1,"pin":"1111"}`

	for i := range FailsPerCaller {
		if c := login("1.1.1.1", wrong); c != http.StatusUnauthorized {
			t.Fatalf("fail %d: %d", i, c)
		}
	}
	// Locked out from this IP, even with the right PIN.
	if c := login("1.1.1.1", right); c != http.StatusTooManyRequests {
		t.Fatalf("after %d fails: %d", FailsPerCaller, c)
	}
	// Another IP (the real owner at the front desk) still gets in.
	if c := login("2.2.2.2", right); c != http.StatusOK {
		t.Fatalf("other IP: %d", c)
	}
	// Rotating IPs: the per-account cap stops it.
	for i := FailsPerCaller; i < FailsPerAccount; i++ {
		login("9.9.9."+string(rune('0'+i%10)), wrong)
	}
	if c := login("3.3.3.3", wrong); c != http.StatusTooManyRequests {
		t.Fatalf("account cap: %d", c)
	}
	// Other staff accounts are unaffected.
	if c := login("1.1.1.1", `{"staffId":2,"pin":"2222"}`); c != http.StatusOK {
		t.Fatalf("other account: %d", c)
	}
}
