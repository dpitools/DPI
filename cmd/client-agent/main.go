package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"medodpi/internal/laboratory"
	"net/http"
	"os"
	"time"
)

func main() {
	method := flag.Int("method", 0, "0 runs the baseline echo; 1 runs the fixed-address controlled Method 1 lab probe")
	flag.Parse()
	if *method != 0 && *method != 1 {
		log.Fatal("only baseline mode 0 and controlled live Method 1 mode 1 are supported")
	}
	token := os.Getenv("MEDODPI_LAB_TOKEN")
	if len(token) < 32 {
		log.Fatal("MEDODPI_LAB_TOKEN must contain at least 32 characters")
	}
	if e := laboratory.VerifyAgentRole("client"); e != nil {
		log.Fatal(e)
	}
	if *method == 1 {
		result, e := laboratory.RunLiveMethod1(token)
		if e != nil {
			log.Fatal(e)
		}
		if e = json.NewEncoder(os.Stdout).Encode(result); e != nil {
			log.Fatal(e)
		}
		return
	}
	body := []byte("MEDODPI_BASELINE_APPLICATION_BYTES")
	r, _ := http.NewRequest("POST", "http://10.10.2.2:8080/echo", bytes.NewReader(body))
	r.Header.Set("X-Medo-Lab-Token", token)
	c := &http.Client{Timeout: 10 * time.Second}
	start := time.Now()
	resp, e := c.Do(r)
	if e != nil {
		log.Fatal(e)
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if e != nil || resp.StatusCode != 200 || !bytes.Equal(body, b) {
		log.Fatal("baseline application byte comparison failed")
	}
	fmt.Printf("baseline application bytes verified: %d bytes, %.3f ms\n", len(b), float64(time.Since(start).Microseconds())/1000)
}
