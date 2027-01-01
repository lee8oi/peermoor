// Command peermoor is the Peermoor entry point. Two subcommands:
// validate <dir> — the builder check of design master-design.md §7.6;
// and serve — the slice server: content + state load, engine, both
// listeners, SIGTERM/SIGINT drain (§4.5).
package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/lee8oi/peermoor/internal/content"
	"github.com/lee8oi/peermoor/internal/engine"
	"github.com/lee8oi/peermoor/internal/event"
	"github.com/lee8oi/peermoor/internal/store"
	"github.com/lee8oi/peermoor/internal/transport"
)

const usage = "usage: peermoor validate <dir>\n" +
	"       peermoor serve [-data dir] [-content dir] [-http addr] [-text addr] [-origin origin]...\n"

// originFlags collects the repeatable -origin values (T17): each
// entry is a full origin string (scheme://host[:port]) handed to
// AllowOrigins as-is — the module matches it exactly (after its own
// normalization), no wildcard parsing here.
type originFlags []string

func (o *originFlags) String() string { return strings.Join(*o, ",") }

func (o *originFlags) Set(v string) error {
	*o = append(*o, v)
	return nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run drives one invocation and returns the process exit code:
// 0 = success (valid world / clean shutdown), 1 = invalid content or
// runtime failure, 2 = usage error. It is the seam main_test.go
// exercises.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr)
	}
	switch args[0] {
	case "validate":
		if len(args) != 2 {
			return usageError(stderr)
		}
		return validate(args[1], stdout, stderr)
	case "serve":
		return serve(args[1:], stdout, stderr)
	default:
		return usageError(stderr)
	}
}

func usageError(stderr io.Writer) int {
	fmt.Fprint(stderr, usage)
	return 2
}

// validate loads (and thereby validates, §7.5) the content dir. Every
// validation error travels one per line on stderr; a valid world
// confirms on stdout.
func validate(dir string, stdout, stderr io.Writer) int {
	if _, err := content.Load(dir); err != nil {
		printErr(stderr, err.Error())
		return 1
	}
	fmt.Fprintf(stdout, "valid: %s\n", dir)
	return 0
}

// serve parses the serve flags and runs the server until SIGTERM or
// SIGINT — both take the identical drain path (§4.5).
func serve(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("peermoor serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	dataDir := fs.String("data", "data", "state directory (§4.2)")
	contentDir := fs.String("content", "content", "content directory (§7.1)")
	httpAddr := fs.String("http", "127.0.0.1:8080", "HTTP/WebSocket listen address (§6.1)")
	textAddr := fs.String("text", "127.0.0.1:4000", "plain-text listen address (§5.1)")
	var origins originFlags
	fs.Var(&origins, "origin",
		"extra allowed WebSocket origin, repeatable — adds to the loopback origins (T17)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		return usageError(stderr)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(stop)
	return serveRun(*contentDir, *dataDir, *httpAddr, *textAddr, origins, stdout, stderr, stop)
}

// serveRun is the serve body with an injectable stop signal (the
// test seam): load content and state, start the engine and both
// listeners, wait for stop, then drain — stop accepting →
// engine.Shutdown(hard) → exit (§4.5). extraOrigins are the
// repeatable -origin values: they are UNIONED with the loopback
// origins (T17) — the flag only adds, loopback stays either way.
func serveRun(contentDir, dataDir, httpAddr, textAddr string, extraOrigins []string, stdout, stderr io.Writer, stop <-chan os.Signal) int {
	world, err := content.Load(contentDir)
	if err != nil {
		printErr(stderr, err.Error())
		return 1
	}
	// Fresh checkout: the dir does not exist yet, and the engine's
	// first dirty tick journals (events.jsonl) before the store's
	// save path ever runs its own MkdirAll — create it up front,
	// 0700 like store.Save (§4.2), or the first append logs
	// "no such file or directory". Before the engine starts, so
	// every serve path finds it; a failure refuses the serve.
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		printErr(stderr, fmt.Errorf("serve: data dir: %w", err).Error())
		return 1
	}
	data := store.New(dataDir)
	if err := data.Load(world); err != nil {
		printErr(stderr, err.Error())
		return 1
	}
	st := data.State()
	eng := engine.New(st, world, event.NewWithNext(st.NextSeq), data, uint64(time.Now().UnixNano()))
	go eng.Run()

	srv := transport.New(data, eng)
	srv.TokenPersist = data // resume tokens persist for accounts (§4.4)

	httpLn, err := net.Listen("tcp", httpAddr)
	if err != nil {
		printErr(stderr, err.Error())
		return 1
	}
	textLn, err := net.Listen("tcp", textAddr)
	if err != nil {
		_ = httpLn.Close()
		printErr(stderr, err.Error())
		return 1
	}
	fmt.Fprintf(stdout, "http listening on %s\n", httpLn.Addr())
	fmt.Fprintf(stdout, "text listening on %s\n", textLn.Addr())

	// /ws origin checking (owner 2026-12-27): allow only the
	// loopback origins the served page runs from, PLUS every
	// -origin value (T17 — union; the flag adds, never replaces).
	// The production origin joins with the VPS task. Each value
	// travels as-is: the module matches origins exactly (after its
	// normalization) and panics at this setup call on a malformed
	// one — never on a request.
	allowed := transport.LocalOrigins(httpLn.Addr().String())
	allowed = append(allowed, extraOrigins...)
	srv.SetOrigins(allowed...)

	httpSrv := newHTTPServer(srv.Handler())
	go func() { _ = httpSrv.Serve(httpLn) }()
	go func() { _ = srv.Serve(textLn) }()

	<-stop

	// Stop accepting, then the engine finishes its tick, saves and
	// closes every sink (§4.5): sessions end on their own.
	_ = httpSrv.Close()
	_ = textLn.Close()
	if err := eng.Shutdown(engine.DefaultShutdownHard); err != nil {
		printErr(stderr, err.Error())
		return 1
	}
	return 0
}

// newHTTPServer builds the serve HTTP server: the transport handler
// behind a 10 s read-header timeout, so a stalled client cannot pin a
// connection open before the request line and headers arrive.
func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
}

// printErr writes a (possibly multi-line) error one line per line.
func printErr(stderr io.Writer, msg string) {
	for _, line := range strings.Split(msg, "\n") {
		fmt.Fprintln(stderr, line)
	}
}
