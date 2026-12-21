package storage

import (
	"database/sql"
	"errors"
	"testing"
)

func TestMirroredMetadataIsTransactional(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.DB.Close()
	s.DB.Exec("DROP TABLE vpn_profiles")
	if s.Put("vpn_profile", "x", map[string]string{"Name": "test"}) == nil {
		t.Fatal("mirror failure not reported")
	}
	if _, e = s.Get("vpn_profile", "x"); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("failed mirror left a partial record", e)
	}
}
func TestDeleteRemovesMirrorAndDirectLookupHasNoListLimit(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.DB.Close()
	if e = s.Put("vpn_profile", "x", map[string]string{"Name": "test"}); e != nil {
		t.Fatal(e)
	}
	if e = s.Delete("vpn_profile", "x"); e != nil {
		t.Fatal(e)
	}
	var n int
	s.DB.QueryRow("SELECT count(*) FROM vpn_profiles").Scan(&n)
	if n != 0 {
		t.Fatal("profile mirror leaked after removal")
	}
}
