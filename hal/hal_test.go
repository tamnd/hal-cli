package hal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// testServer starts a httptest.Server with mux and returns a Client
// pointed at it with pacing and retries disabled for fast tests.
func testServer(t *testing.T, mux *http.ServeMux) (*httptest.Server, *Client) {
	t.Helper()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	return srv, NewClient(cfg)
}

// minSearch returns a minimal wireSearch JSON body with the given docs.
func minSearch(numFound int, docs []wireDoc) wireSearch {
	w := wireSearch{}
	w.Response.NumFound = numFound
	w.Response.Docs = docs
	return w
}

func TestSearch(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "" {
			t.Error("q param missing")
		}
		_ = json.NewEncoder(w).Encode(minSearch(42, []wireDoc{
			{
				HalID:     "hal-00000001",
				Titles:    []string{"A Great Paper"},
				AuthLast:  []string{"Dupont"},
				AuthFirst: []string{"Jean"},
				Year:      2023,
				DocType:   "ART",
				URI:       "https://hal.science/hal-00000001",
				Languages: []string{"fr"},
			},
		}))
	})
	_, c := testServer(t, mux)

	docs, total, err := c.Search(context.Background(), "machine learning", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 42 {
		t.Errorf("total = %d, want 42", total)
	}
	if len(docs) != 1 {
		t.Fatalf("len(docs) = %d, want 1", len(docs))
	}
	d := docs[0]
	if d.ID != "hal-00000001" {
		t.Errorf("ID = %q, want hal-00000001", d.ID)
	}
	if d.Title != "A Great Paper" {
		t.Errorf("Title = %q, want A Great Paper", d.Title)
	}
	if len(d.Authors) != 1 || d.Authors[0] != "Jean Dupont" {
		t.Errorf("Authors = %v, want [Jean Dupont]", d.Authors)
	}
	if d.Year != 2023 {
		t.Errorf("Year = %d, want 2023", d.Year)
	}
	if d.DocType != "ART" {
		t.Errorf("DocType = %q, want ART", d.DocType)
	}
	if d.Language != "fr" {
		t.Errorf("Language = %q, want fr", d.Language)
	}
}

func TestGetDocument(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		if q != "halId_s:hal-04987097" {
			t.Errorf("q = %q, want halId_s:hal-04987097", q)
		}
		_ = json.NewEncoder(w).Encode(minSearch(1, []wireDoc{
			{
				HalID:      "hal-04987097",
				Titles:     []string{"Deep Learning in Science"},
				AuthLast:   []string{"Martin", "Leroy"},
				AuthFirst:  []string{"Alice", "Bob"},
				Year:       2024,
				DocType:    "COMM",
				SubDomains: []string{"cs"},
				URI:        "https://hal.science/hal-04987097",
				Abstracts:  []string{"This paper covers deep learning."},
				Languages:  []string{"en"},
			},
		}))
	})
	_, c := testServer(t, mux)

	d, err := c.GetDocument(context.Background(), "hal-04987097")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "hal-04987097" {
		t.Errorf("ID = %q, want hal-04987097", d.ID)
	}
	if d.Title != "Deep Learning in Science" {
		t.Errorf("Title = %q", d.Title)
	}
	if len(d.Authors) != 2 {
		t.Errorf("Authors len = %d, want 2", len(d.Authors))
	}
	if d.Authors[0] != "Alice Martin" {
		t.Errorf("Authors[0] = %q, want Alice Martin", d.Authors[0])
	}
	if d.Domain != "cs" {
		t.Errorf("Domain = %q, want cs", d.Domain)
	}
	if d.Abstract != "This paper covers deep learning." {
		t.Errorf("Abstract = %q", d.Abstract)
	}
}

func TestGetDocumentNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(minSearch(0, nil))
	})
	_, c := testServer(t, mux)

	_, err := c.GetDocument(context.Background(), "hal-99999999")
	if err == nil {
		t.Fatal("expected error for missing document")
	}
}

func TestSearchByDomain(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/", func(w http.ResponseWriter, r *http.Request) {
		fq := r.URL.Query().Get("fq")
		if fq != "subDomain_s:math" {
			t.Errorf("fq = %q, want subDomain_s:math", fq)
		}
		_ = json.NewEncoder(w).Encode(minSearch(500, []wireDoc{
			{HalID: "hal-00000010", Titles: []string{"Algebra Basics"}, SubDomains: []string{"math"}},
			{HalID: "hal-00000011", Titles: []string{"Topology"}, SubDomains: []string{"math"}},
		}))
	})
	_, c := testServer(t, mux)

	docs, total, err := c.SearchByDomain(context.Background(), "math", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 500 {
		t.Errorf("total = %d, want 500", total)
	}
	if len(docs) != 2 {
		t.Errorf("len = %d, want 2", len(docs))
	}
	if docs[0].ID != "hal-00000010" {
		t.Errorf("docs[0].ID = %q, want hal-00000010", docs[0].ID)
	}
}

func TestRecent(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/", func(w http.ResponseWriter, r *http.Request) {
		sort := r.URL.Query().Get("sort")
		if sort != "modifiedDate_tdate+desc" {
			t.Errorf("sort = %q, want modifiedDate_tdate+desc", sort)
		}
		_ = json.NewEncoder(w).Encode(minSearch(4500000, []wireDoc{
			{HalID: "hal-99990001", Titles: []string{"New Paper"}},
			{HalID: "hal-99990002", Titles: []string{"Newer Paper"}},
		}))
	})
	_, c := testServer(t, mux)

	docs, err := c.Recent(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 {
		t.Errorf("len = %d, want 2", len(docs))
	}
	if docs[0].ID != "hal-99990001" {
		t.Errorf("docs[0].ID = %q, want hal-99990001", docs[0].ID)
	}
}

func TestRetryOn503(t *testing.T) {
	var hits int
	mux := http.NewServeMux()
	mux.HandleFunc("/search/", func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(minSearch(1, []wireDoc{
			{HalID: "hal-00000042", Titles: []string{"Recovered"}},
		}))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	// shorten backoff so the test doesn't take 1+ seconds
	c := NewClient(cfg)

	start := time.Now()
	docs, _, err := c.Search(context.Background(), "test", 5, 0)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("unexpected error after retries: %v", err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if len(docs) == 0 || docs[0].ID != "hal-00000042" {
		t.Errorf("docs = %v, want [{hal-00000042 ...}]", docs)
	}
	// first retry waits 500ms, second waits 1s — total >= 500ms
	if elapsed < 500*time.Millisecond {
		t.Errorf("elapsed %v: retries did not back off", elapsed)
	}
}

func TestToDocumentZipAuthors(t *testing.T) {
	w := wireDoc{
		HalID:     "hal-00000099",
		Titles:    []string{"Test"},
		AuthLast:  []string{"Smith", "Jones"},
		AuthFirst: []string{"Alice"},
	}
	d := toDocument(w)
	// one matched pair + one last-name-only
	if len(d.Authors) != 2 {
		t.Fatalf("Authors len = %d, want 2", len(d.Authors))
	}
	if d.Authors[0] != "Alice Smith" {
		t.Errorf("Authors[0] = %q, want Alice Smith", d.Authors[0])
	}
	if d.Authors[1] != "Jones" {
		t.Errorf("Authors[1] = %q, want Jones", d.Authors[1])
	}
}
