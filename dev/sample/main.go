// Command sample is a small HTTP service for trying out and measuring the
// inner loop. It stands in for tada's own services until they exist.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

// Edit this, save, and reload the page.
const greeting = "hello from tada"

func main() {
	addr := ":8080"
	host, _ := os.Hostname()
	http.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%s (%s)\n", greeting, host)
	})
	log.Printf("sample listens on %s: %s", addr, greeting)
	log.Fatal(http.ListenAndServe(addr, nil))
}
