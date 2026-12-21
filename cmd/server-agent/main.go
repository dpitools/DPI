package main

import (
	"fmt"
	"io"
	"log"
	"medodpi/internal/laboratory"
	"net/http"
	"os"
	"time"
)

func main() {
	token := os.Getenv("MEDODPI_LAB_TOKEN")
	if len(token) < 32 {
		log.Fatal("MEDODPI_LAB_TOKEN must contain at least 32 characters")
	}
	if e := laboratory.VerifyAgentRole("server"); e != nil {
		log.Fatal(e)
	}
	m := http.NewServeMux()
	m.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Medo-Lab-Token") != token {
			http.Error(w, "unauthorized", 401)
			return
		}
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
		if e != nil {
			http.Error(w, "body too large", 413)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(b)
		fmt.Fprintf(os.Stderr, "application received %d bytes at %s\n", len(b), time.Now().UTC().Format(time.RFC3339Nano))
	})
	s := &http.Server{Addr: "10.10.2.2:8080", Handler: m, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}
