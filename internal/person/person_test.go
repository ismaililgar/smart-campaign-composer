package person_test

import (
	"errors"
	"strings"
	"testing"

	"campaign-composer/internal/person"
	"campaign-composer/internal/person/persontest"
)

func TestValidName(t *testing.T) {
	for _, c := range persontest.NameCases {
		if got := person.ValidName(c.Name); got != c.Valid {
			t.Errorf("%s: ValidName(%q) = %v, want %v", c.Label, c.Name, got, c.Valid)
		}
	}
	if person.ValidName("Ali\xff") {
		t.Error("invalid UTF-8 accepted")
	}
}

func TestProvinces(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range person.Provinces {
		seen[name] = true
	}
	if len(person.Provinces) != 81 || len(seen) != 81 {
		t.Fatalf("got %d provinces, %d distinct, want 81", len(person.Provinces), len(seen))
	}
}

func TestValidate(t *testing.T) {
	longest := strings.Repeat("ş", 50)
	for _, c := range []struct {
		first, last, city string
		wantErr           error
	}{
		{"Ayşe", "Yılmaz", "İstanbul", nil},
		{longest, longest, "Afyonkarahisar", nil},
		{"", "Yılmaz", "İstanbul", person.ErrFirstName},
		{"Ayşe", "Y1", "İstanbul", person.ErrLastName},
		{"Ayşe", "Yılmaz", "", person.ErrCity},
		{"Ayşe", "Yılmaz", "Istanbul", person.ErrCity},
		{"Ayşe", "Yılmaz", "istanbul", person.ErrCity},
		{"Ayşe", "Yılmaz", "Londra", person.ErrCity},
		{"Ayşe", "Yılmaz", "İstanbul ", person.ErrCity},
	} {
		if err := person.Validate(c.first, c.last, c.city); !errors.Is(err, c.wantErr) {
			t.Errorf("Validate(%q, %q, %q) = %v, want %v", c.first, c.last, c.city, err, c.wantErr)
		}
	}
}
