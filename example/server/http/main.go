// HTTP backend server for testing gateway forwarding.
// Run on a port (e.g. 9090), set gateway httpBackendURL to http://127.0.0.1:9090,
// then requests via the gateway will be forwarded here.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"sort"
)

func main() {
	port := flag.Int("port", 9090, "listen port for backend server")
	flag.Parse()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "method=%s\npath=%s\n", r.Method, r.URL.Path)
		fmt.Fprintln(w, "headers:")
		var names []string
		for k := range r.Header {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			fmt.Fprintf(w, "  %s: %s\n", k, r.Header.Get(k))
		}
		if r.Body != nil {
			body, _ := io.ReadAll(r.Body)
			if len(body) > 0 {
				fmt.Fprintf(w, "body=%s\n", string(body))
			}
		}
	})

	addr := fmt.Sprintf(":%d", *port)
	fmt.Printf("backend HTTP server listening on %s (use as gateway httpBackendURL)\n", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		panic(err)
	}
}
