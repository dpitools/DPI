// controlled-endpoint provides browser receipt evidence for an operator-owned
// HTTPS deployment. It performs no packet manipulation or VPN configuration.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func receipt(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	run := r.URL.Query().Get("__medodpi_run")
	if len(run) != 24 {
		http.Error(w, "missing experiment identity", 400)
		return
	}
	for _, c := range run {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			http.Error(w, "invalid experiment identity", 400)
			return
		}
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || net.ParseIP(peer) == nil {
		http.Error(w, "peer address unavailable", 500)
		return
	}
	// Forwarded headers are deliberately ignored: only the actual socket peer
	// supports this evidence contract. Deploy directly, without a reverse proxy.
	w.Header().Set("X-Medo-Run-ID", run)
	w.Header().Set("X-Medo-Peer-IP", peer)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	fmt.Fprint(w, "<!doctype html><html><head><title>MedoDPI controlled receipt</title></head><body><p>Controlled HTTPS browser request received.</p></body></html>")
}

func main() {
	listen := flag.String("listen", "127.0.0.1:9443", "HTTPS listen address")
	cert := flag.String("cert", "", "TLS certificate PEM")
	key := flag.String("key", "", "TLS private key PEM")
	flag.Parse()
	if *cert == "" || *key == "" {
		log.Fatal("provide --cert and --key for your owned HTTPS endpoint")
	}
	server := &http.Server{Addr: *listen, Handler: http.HandlerFunc(receipt), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("Controlled HTTPS receipt endpoint listening on %s; no request URLs or headers logged", *listen)
	if err := server.ListenAndServeTLS(*cert, *key); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
