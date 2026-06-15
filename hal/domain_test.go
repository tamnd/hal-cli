package hal

import (
	"testing"
)

// TestDomainInfo checks that the domain advertises the correct scheme and host.
func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "hal" {
		t.Errorf("Scheme = %q, want hal", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "hal" {
		t.Errorf("Identity.Binary = %q, want hal", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in      string
		wantTyp string
		wantID  string
	}{
		{"hal-04987097", "document", "hal-04987097"},
		{"  hal-00000001  ", "document", "hal-00000001"},
		{"some-arbitrary-string", "document", "some-arbitrary-string"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil {
			t.Errorf("Classify(%q) error: %v", tc.in, err)
			continue
		}
		if typ != tc.wantTyp {
			t.Errorf("Classify(%q) type = %q, want %q", tc.in, typ, tc.wantTyp)
		}
		if id != tc.wantID {
			t.Errorf("Classify(%q) id = %q, want %q", tc.in, id, tc.wantID)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Fatal("expected error for empty input")
	}
	_, _, err = Domain{}.Classify("   ")
	if err == nil {
		t.Fatal("expected error for whitespace-only input")
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		typ  string
		id   string
		want string
	}{
		{"document", "hal-04987097", "https://hal.science/hal-04987097"},
		{"document", "hal-00000001", "https://hal.science/hal-00000001"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.typ, tc.id)
		if err != nil {
			t.Errorf("Locate(%q, %q) error: %v", tc.typ, tc.id, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Locate(%q, %q) = %q, want %q", tc.typ, tc.id, got, tc.want)
		}
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "hal-00000001")
	if err == nil {
		t.Fatal("expected error for unknown resource type")
	}
}
