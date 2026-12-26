package lab

import (
	"net/http"
	"testing"
)

type stubTransport func(*http.Request) (*http.Response, error)

func (fn stubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

// The inventory client must reject writes before any request reaches the wire.
func TestInventoryBoundary(t *testing.T) {
	calls := 0
	transport := readOnlyInventory{&http.Client{Transport: stubTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 307, Header: http.Header{"Location": {"https://elsewhere.invalid/"}}}, nil
	})}}
	for _, test := range []struct{ method, url string }{
		{"PUT", "https://aws:9297/"}, {"POST", "https://aws:9297/"},
		{"DELETE", "https://aws:9297/"}, {"GET", "https://aws:9297/report"},
		{"GET", "http://aws:9297/"}, {"GET", "https://elsewhere.invalid/"},
	} {
		req, err := http.NewRequest(test.method, test.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = transport.Do(req); err == nil || calls != 0 {
			t.Fatalf("unexpected dispatch for %s %s", test.method, test.url)
		}
	}
	req, err := http.NewRequest("GET", "https://aws:9297/", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := transport.Do(req)
	if err != nil || calls != 1 || res.StatusCode != 307 {
		t.Fatalf("expected just one local list request, got %d calls with error %v", calls, err)
	}
	res.Body.Close()
}
