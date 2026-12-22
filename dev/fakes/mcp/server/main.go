// Command server runs the MCP server for tests on port 8080. It is only for
// compose and kind, and never in a release.
package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"tada/dev/fakes/mcp"
)

func main() {
	key := ""
	if file := os.Getenv("KEY_FILE"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		key = strings.TrimSpace(string(data))
	}
	server := &http.Server{Addr: ":8080", Handler: mcp.New(key), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("the MCP server for tests listens on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
