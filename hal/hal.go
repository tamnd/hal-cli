// Package hal is the library behind the hal command line:
// the HTTP client, request shaping, and the typed data models for
// archives-ouvertes.fr (HAL Open Archive).
//
// The Client sets a real User-Agent, paces requests, and retries transient
// failures (429 and 5xx). Build endpoint calls and JSON decoding on top of it.
package hal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Host is the API host for HAL open archive.
const Host = "api.archives-ouvertes.fr"

// baseURL is the root every request is built from.
const baseURL = "https://" + Host

// defaultUserAgent identifies the client to HAL.
const defaultUserAgent = "hal-cli/0.1.0 (github.com/tamnd/hal-cli)"

// defaultFL is the comma-separated list of fields requested in every search.
const defaultFL = "halId_s,title_s,authLastName_s,authFirstName_s,publicationDateY_i,subDomain_s,uri_s,docType_s,language_s"

// Config holds all tuneable Client parameters.
type Config struct {
	BaseURL   string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
	UserAgent string
}

// DefaultConfig returns sensible defaults: 300 ms pacing, 3 retries, 30 s timeout.
func DefaultConfig() Config {
	return Config{
		BaseURL:   baseURL,
		Rate:      300 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
		UserAgent: defaultUserAgent,
	}
}

// Client talks to the HAL API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client built from cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

func (c *Client) pace() {
	if c.cfg.Rate > 0 {
		if since := time.Since(c.last); since < c.cfg.Rate {
			time.Sleep(c.cfg.Rate - since)
		}
	}
	c.last = time.Now()
}

func (c *Client) get(ctx context.Context, rawURL string, out any) error {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			d := time.Duration(attempt) * 500 * time.Millisecond
			if d > 5*time.Second {
				d = 5 * time.Second
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
			}
		}
		c.pace()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", c.cfg.UserAgent)
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("not found")
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return json.Unmarshal(body, out)
	}
	return fmt.Errorf("all retries exhausted: %w", lastErr)
}

// --- wire types ---

type wireDoc struct {
	HalID      string   `json:"halId_s"`
	Titles     []string `json:"title_s"`
	AuthLast   []string `json:"authLastName_s"`
	AuthFirst  []string `json:"authFirstName_s"`
	Year       int      `json:"publicationDateY_i"`
	SubDomains []string `json:"subDomain_s"`
	URI        string   `json:"uri_s"`
	Abstracts  []string `json:"abstract_s"`
	DocType    string   `json:"docType_s"`
	Languages  []string `json:"language_s"`
}

type wireSearch struct {
	Response struct {
		NumFound int       `json:"numFound"`
		Start    int       `json:"start"`
		Docs     []wireDoc `json:"docs"`
	} `json:"response"`
}

// --- public output type ---

// Document is a single HAL publication record.
type Document struct {
	ID       string   `json:"id"                kit:"id"`
	Title    string   `json:"title"`
	Authors  []string `json:"authors,omitempty"`
	Year     int      `json:"year,omitempty"`
	DocType  string   `json:"doc_type,omitempty"`
	Domain   string   `json:"domain,omitempty"`
	Language string   `json:"language,omitempty"`
	URI      string   `json:"uri,omitempty"`
	Abstract string   `json:"abstract,omitempty"`
}

// toDocument converts the wire representation to a Document.
func toDocument(w wireDoc) *Document {
	d := &Document{
		ID:      w.HalID,
		Year:    w.Year,
		DocType: w.DocType,
		URI:     w.URI,
	}
	if len(w.Titles) > 0 {
		d.Title = w.Titles[0]
	}
	if len(w.SubDomains) > 0 {
		d.Domain = w.SubDomains[0]
	}
	if len(w.Languages) > 0 {
		d.Language = w.Languages[0]
	}
	if len(w.Abstracts) > 0 {
		d.Abstract = w.Abstracts[0]
	}
	// zip first + last names into "First Last"
	n := len(w.AuthLast)
	if len(w.AuthFirst) < n {
		n = len(w.AuthFirst)
	}
	for i := 0; i < n; i++ {
		d.Authors = append(d.Authors, strings.TrimSpace(w.AuthFirst[i]+" "+w.AuthLast[i]))
	}
	// append any remaining last-name-only entries
	for i := n; i < len(w.AuthLast); i++ {
		d.Authors = append(d.Authors, w.AuthLast[i])
	}
	return d
}

// buildSearchURL constructs the search endpoint URL with the given params.
func (c *Client) buildSearchURL(q string, fq string, sort string, rows, start int) string {
	v := url.Values{}
	v.Set("q", q)
	v.Set("wt", "json")
	v.Set("rows", fmt.Sprintf("%d", rows))
	v.Set("start", fmt.Sprintf("%d", start))
	v.Set("fl", defaultFL)
	if fq != "" {
		v.Set("fq", fq)
	}
	if sort != "" {
		v.Set("sort", sort)
	}
	return c.cfg.BaseURL + "/search/?" + v.Encode()
}

// Search performs a full-text search. Returns documents, total count, and any error.
func (c *Client) Search(ctx context.Context, query string, limit, start int) ([]*Document, int, error) {
	u := c.buildSearchURL(query, "", "", limit, start)
	var w wireSearch
	if err := c.get(ctx, u, &w); err != nil {
		return nil, 0, err
	}
	docs := make([]*Document, 0, len(w.Response.Docs))
	for _, d := range w.Response.Docs {
		docs = append(docs, toDocument(d))
	}
	return docs, w.Response.NumFound, nil
}

// GetDocument fetches a single document by HAL ID (e.g., "hal-04987097").
func (c *Client) GetDocument(ctx context.Context, halID string) (*Document, error) {
	u := c.buildSearchURL("halId_s:"+halID, "", "", 1, 0)
	var w wireSearch
	if err := c.get(ctx, u, &w); err != nil {
		return nil, err
	}
	if len(w.Response.Docs) == 0 {
		return nil, fmt.Errorf("document not found: %s", halID)
	}
	return toDocument(w.Response.Docs[0]), nil
}

// SearchByDomain searches publications within a specific domain (e.g., "math", "cs", "physics").
func (c *Client) SearchByDomain(ctx context.Context, domain string, limit, start int) ([]*Document, int, error) {
	u := c.buildSearchURL("*", "subDomain_s:"+domain, "", limit, start)
	var w wireSearch
	if err := c.get(ctx, u, &w); err != nil {
		return nil, 0, err
	}
	docs := make([]*Document, 0, len(w.Response.Docs))
	for _, d := range w.Response.Docs {
		docs = append(docs, toDocument(d))
	}
	return docs, w.Response.NumFound, nil
}

// Recent returns the most recently modified documents.
func (c *Client) Recent(ctx context.Context, limit int) ([]*Document, error) {
	u := c.buildSearchURL("*", "", "modifiedDate_tdate+desc", limit, 0)
	var w wireSearch
	if err := c.get(ctx, u, &w); err != nil {
		return nil, err
	}
	docs := make([]*Document, 0, len(w.Response.Docs))
	for _, d := range w.Response.Docs {
		docs = append(docs, toDocument(d))
	}
	return docs, nil
}
