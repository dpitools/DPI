package experiment

import "testing"

func TestBrowserMultiMethodPreflightFailsClosed(t *testing.T) {
	check, err := CheckBrowserMultiMethodCompatibility([]int{37, 39}, "AUTO")
	if err != nil {
		t.Fatal(err)
	}
	if check.Status != "COMPATIBLE" || !check.ExecutionAvailable || check.ProposedStrategy != "SIMULTANEOUS_COMPATIBLE_ACTIVE" || len(check.Methods) != 2 {
		t.Fatalf("unexpected multi-method plan: %+v", check)
	}
	for _, method := range check.Methods {
		if !method.BrowserSupported || method.Variant < 0 || method.Operation == "" {
			t.Fatalf("method capability was not resolved from the registry: %+v", method)
		}
	}

	check, err = CheckBrowserMultiMethodCompatibility([]int{37, 13}, "AUTO")
	if err != nil {
		t.Fatal(err)
	}
	if check.Status != "MISSING_REQUIREMENTS" || check.ExecutionAvailable || len(check.Reasons) == 0 {
		t.Fatalf("unsupported browser method did not report its missing adapter: %+v", check)
	}

	check, err = CheckBrowserMultiMethodCompatibility([]int{37, 39}, "SIMULTANEOUS_COMPATIBLE_ACTIVE")
	if err != nil {
		t.Fatal(err)
	}
	if check.Status != "COMPATIBLE" || !check.ExecutionAvailable {
		t.Fatalf("registered TLS composition contract was rejected: %+v", check)
	}
	check, err = CheckBrowserMultiMethodCompatibility([]int{3, 39}, "SIMULTANEOUS_COMPATIBLE_ACTIVE")
	if err != nil || check.Status != "INCOMPATIBLE" || check.ExecutionAvailable {
		t.Fatalf("raw TCP operation incorrectly composed with TLS records: %+v %v", check, err)
	}
}

func TestBrowserMultiMethodPreflightValidatesSelection(t *testing.T) {
	for _, ids := range [][]int{{37}, {37, 39, 38, 37}, {37, 37}, {37, 999}} {
		if _, err := CheckBrowserMultiMethodCompatibility(ids, "AUTO"); err == nil {
			t.Fatalf("invalid selection accepted: %v", ids)
		}
	}
	if _, err := CheckBrowserMultiMethodCompatibility([]int{37, 39}, "invented"); err == nil {
		t.Fatal("unknown strategy accepted")
	}
}
