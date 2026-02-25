// HTTP client: sends requests to the gateway for testing.
// Run gateway first (e.g. on 8080) with httpBackendURL pointing at example/server/http,
// then run this to hit the gateway and see the forwarded response from the backend.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
)

func main() {
	gatewayURL := flag.String("gateway", "http://localhost:8080", "gateway base URL")
	flag.Parse()

	base := *gatewayURL
	tests := []struct {
		name string
		do   func() (*http.Response, error)
	}{
		{
			name: "GET /api/hello",
			do:   func() (*http.Response, error) { return http.Get(base + "/api/hello") },
		},
		{
			name: "POST /api/echo with body",
			do: func() (*http.Response, error) {
				return http.Post(base+"/api/echo", "application/json", bytes.NewReader([]byte(`{"msg":"hello"}`)))
			},
		},
		{
			name: "GET /ping with X-Request-Id",
			do: func() (*http.Response, error) {
				req, _ := http.NewRequest(http.MethodGet, base+"/ping", nil)
				req.Header.Set("X-Request-Id", "client-test-id")
				return http.DefaultClient.Do(req)
			},
		},
	}

	for _, t := range tests {
		fmt.Printf("\n--- %s ---\n", t.name)
		resp, err := t.do()
		if err != nil {
			fmt.Printf("error: %v\n", err)
			continue
		}
		fmt.Printf("status: %d\n", resp.StatusCode)
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		fmt.Printf("body:\n%s\n", string(body))
	}
}
