package experiment

import "testing"

func TestBrowserValidationDistinguishesUDPRelayFromCONNECT(t *testing.T) {
	config := func(id int, transport string) Config {
		return Config{Method: id, Variant: 0, Trials: 1, Execution: "live", Confirmed: true, Transport: transport,
			Browser: &BrowserConfig{Browser: "chromium", Authorized: true, Mode: "DIRECT"}}
	}
	for _, id := range []int{31, 32, 33, 34, 45, 46, 50} {
		check, err := Validate(config(id, "udp"))
		if err != nil || !check.Available {
			t.Fatalf("UDP browser adapter %d blocked: %+v %v", id, check, err)
		}
	}
	check, err := Validate(config(39, "udp"))
	if err != nil || check.Available {
		t.Fatalf("UDP accepted for TLS CONNECT adapter: %+v %v", check, err)
	}
	for _, id := range []int{31, 42} {
		c := config(id, "udp")
		c.Browser.Browser = "manual"
		check, err = Validate(c)
		if err != nil || check.Available || len(check.Missing) == 0 {
			t.Fatalf("manual browser UDP incorrectly available: %+v %v", check, err)
		}
	}
}
