// Command shorty runs the demo URL shortener on :8080.
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/janardhannallapati/agent-cell-showcase/shorty"
)

func main() {
	srv := &http.Server{Addr: ":8080", Handler: shorty.Handler(shorty.NewStore()), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("shorty listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
