package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeStore is an in-memory Store so the tests need no database.
type fakeStore struct {
	subs    map[string]Subscriber
	pingErr error
}

func newFake() *fakeStore {
	return &fakeStore{subs: map[string]Subscriber{
		"999700000000001": {IMSI: "999700000000001", Slices: []Slice{{SST: 1, DNNs: []string{"internet"}}}},
	}}
}

func (f *fakeStore) Ping(ctx context.Context) error { return f.pingErr }
func (f *fakeStore) List(ctx context.Context) ([]Subscriber, error) {
	out := []Subscriber{}
	for _, s := range f.subs {
		out = append(out, s)
	}
	return out, nil
}
func (f *fakeStore) Get(ctx context.Context, imsi string) (Subscriber, error) {
	s, ok := f.subs[imsi]
	if !ok {
		return Subscriber{}, ErrNotFound
	}
	return s, nil
}
func (f *fakeStore) Add(ctx context.Context, n NewSubscriber) error {
	if _, ok := f.subs[n.IMSI]; ok {
		return ErrExists
	}
	f.subs[n.IMSI] = Subscriber{IMSI: n.IMSI}
	return nil
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	f := newFake()
	h := NewRouter(f)
	if rec := do(t, h, "GET", "/health", ""); rec.Code != http.StatusOK {
		t.Fatalf("healthy: got %d", rec.Code)
	}
	f.pingErr = errors.New("down")
	if rec := do(t, h, "GET", "/health", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("db down: got %d", rec.Code)
	}
}

func TestListSubscribers(t *testing.T) {
	rec := do(t, NewRouter(newFake()), "GET", "/subscribers", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"count":1`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestGetSubscriber(t *testing.T) {
	h := NewRouter(newFake())
	cases := []struct {
		path string
		want int
	}{
		{"/subscribers/999700000000001", http.StatusOK},
		{"/subscribers/999700000000099", http.StatusNotFound},
		{"/subscribers/12345", http.StatusBadRequest},
	}
	for _, c := range cases {
		if rec := do(t, h, "GET", c.path, ""); rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.path, rec.Code, c.want)
		}
	}
}

func TestAddSubscriber(t *testing.T) {
	h := NewRouter(newFake())
	good := `{"imsi":"999700000000002","k":"465B5CE8B199B49FAA5F0A2EE238A6BC","opc":"E8ED289DEBA952E4283B54E88E6183CA"}`
	cases := []struct {
		name, body string
		want       int
	}{
		{"valid", good, http.StatusCreated},
		{"duplicate", good, http.StatusConflict},
		{"short imsi", `{"imsi":"123","k":"465B5CE8B199B49FAA5F0A2EE238A6BC","opc":"E8ED289DEBA952E4283B54E88E6183CA"}`, http.StatusBadRequest},
		{"bad key", `{"imsi":"999700000000003","k":"XYZ","opc":"E8ED289DEBA952E4283B54E88E6183CA"}`, http.StatusBadRequest},
		{"unknown field", `{"imsi":"999700000000004","k":"465B5CE8B199B49FAA5F0A2EE238A6BC","opc":"E8ED289DEBA952E4283B54E88E6183CA","admin":true}`, http.StatusBadRequest},
		{"not json", `hello`, http.StatusBadRequest},
	}
	for _, c := range cases {
		if rec := do(t, h, "POST", "/subscribers", c.body); rec.Code != c.want {
			t.Errorf("%s: got %d, want %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}

func TestKeysNeverReturned(t *testing.T) {
	rec := do(t, NewRouter(newFake()), "GET", "/subscribers", "")
	body := strings.ToLower(rec.Body.String())
	if strings.Contains(body, `"k"`) || strings.Contains(body, "opc") {
		t.Fatalf("security keys leaked: %s", body)
	}
}
