package tests

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mini-key-value/server"
	"mini-key-value/store"
)

// newTestHandler makes a fresh server with an empty store.
func newTestHandler() http.Handler {
	s := store.NewStore()
	srv := server.NewServer(s, "test-node", "8080", nil)
	return srv.Handler()
}

// send makes a fake request and returns the recorded response.
// No real server or network is used.
func send(h http.Handler, method string, path string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPutThenGet(t *testing.T) {
	h := newTestHandler()

	rec := send(h, "PUT", "/keys/name", `{"value":"ashutosh"}`)
	if rec.Code != 200 {
		t.Fatalf("PUT: expected 200, got %d", rec.Code)
	}

	rec = send(h, "GET", "/keys/name", "")
	if rec.Code != 200 {
		t.Fatalf("GET: expected 200, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "ashutosh") == false {
		t.Fatal("GET: expected body to contain ashutosh, got " + rec.Body.String())
	}
}

func TestServerGetMissingKey(t *testing.T) {
	h := newTestHandler()

	rec := send(h, "GET", "/keys/nothing", "")
	if rec.Code != 404 {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestPutBadJSON(t *testing.T) {
	h := newTestHandler()

	rec := send(h, "PUT", "/keys/name", "this is not json")
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestEmptyKey(t *testing.T) {
	h := newTestHandler()

	rec := send(h, "GET", "/keys/", "")
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestDeleteThenGet(t *testing.T) {
	h := newTestHandler()

	send(h, "PUT", "/keys/name", `{"value":"ashutosh"}`)

	rec := send(h, "DELETE", "/keys/name", "")
	if rec.Code != 200 {
		t.Fatalf("DELETE: expected 200, got %d", rec.Code)
	}

	rec = send(h, "GET", "/keys/name", "")
	if rec.Code != 404 {
		t.Fatalf("GET after delete: expected 404, got %d", rec.Code)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := newTestHandler()

	rec := send(h, "POST", "/keys/name", "")
	if rec.Code != 405 {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestStatus(t *testing.T) {
	h := newTestHandler()

	rec := send(h, "GET", "/status", "")
	if rec.Code != 200 {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	if strings.Contains(body, `"id":"test-node"`) == false {
		t.Fatal("expected node id in body, got " + body)
	}
	if strings.Contains(body, `"state":"leader"`) == false {
		t.Fatal("expected state leader in body, got " + body)
	}
}
