// Command fda-ph-license-renewal-tracker keeps every licence a Philippine
// pharmacy, diagnostic laboratory or clinic holds in one register — the FDA
// Licence to Operate, the DOH facility licence, the DTI or SEC registration,
// the barangay clearance and the mayor's permit — across the four authorities
// that issue them and the different cycles they run on, and answers the
// question that matters on a Monday morning: what lapses next, and what day do
// I actually have to be at a counter.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address, stores the register in
// a plain JSON file and the document vault in a folder beside it, both on this
// machine. It makes no outbound network connection of any kind: no telemetry,
// no update check, no link to any government portal, and it does not send the
// reminders it writes — it hands you a link to send them yourself.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8270", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./fda-ph-license-renewal-tracker-data.json", "path to the local data file; the document vault is a folder beside it")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("fda-ph-license-renewal-tracker: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		// A twenty megabyte scan over a loopback connection is quick, but a
		// phone photographing a permit on a slow disk is not, so the read
		// timeout is generous where the header timeout is not.
		ReadTimeout:  5 * time.Minute,
		WriteTimeout: 5 * time.Minute,
		IdleTimeout:  2 * time.Minute,
	}

	// This is the whole of what this tool ever logs: where it is listening and
	// which files it is using. No request is logged, and nothing about a
	// licence, a person or a stored document is ever written to a log.
	out := log.New(os.Stdout, "", 0)
	out.Printf("FDA-PH licence and renewal tracker")
	out.Printf("  open       http://%s", listener.Addr().String())
	out.Printf("  data file  %s", store.Path())
	out.Printf("  vault      %s", store.VaultDir())
	out.Printf("  offline    nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
