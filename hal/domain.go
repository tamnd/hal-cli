package hal

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the HAL Open Archive kit driver.
type Domain struct{}

// Info describes the scheme, hostnames, and identity for the hal binary.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "hal",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "hal",
			Short:  "A command line for HAL Open Archive (archives-ouvertes.fr).",
			Long: `A command line for HAL Open Archive (archives-ouvertes.fr).

hal reads public research publications from the HAL open archive,
which hosts over 4.5 million French and international academic papers.
No API key required.`,
			Site: "https://hal.science",
			Repo: "https://github.com/tamnd/hal-cli",
		},
	}
}

// Register installs the client factory and all commands onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "search", Group: "read", List: true,
		Summary: "Full-text search across all publications (--limit, --start)",
		Args:    []kit.Arg{{Name: "query", Help: "text search query"}}}, searchDocs)

	kit.Handle(app, kit.OpMeta{Name: "document", Group: "read", Single: true,
		Summary:  "Fetch a single publication by HAL ID (e.g. hal-04987097)",
		URIType:  "document",
		Resolver: true,
		Args:     []kit.Arg{{Name: "hal-id", Help: "HAL document ID"}}}, getDocument)

	kit.Handle(app, kit.OpMeta{Name: "domain", Group: "read", List: true,
		Summary: "List publications in a domain: math, physics, cs, bio, econ (--limit, --start)",
		Args:    []kit.Arg{{Name: "name", Help: "domain name (math, physics, cs, bio, econ)"}}}, searchDomain)

	kit.Handle(app, kit.OpMeta{Name: "recent", Group: "read", List: true,
		Summary: "Most recently modified publications (--limit)"}, recentDocs)
}

// newClient builds the Client from the kit-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- input structs ---

type searchInput struct {
	Query  string  `kit:"arg"          help:"text search query"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Start  int     `kit:"flag"         help:"offset for pagination"`
	Client *Client `kit:"inject"`
}

type documentInput struct {
	HalID  string  `kit:"arg"    help:"HAL document ID (e.g. hal-04987097)"`
	Client *Client `kit:"inject"`
}

type domainInput struct {
	Name   string  `kit:"arg"          help:"domain name (math, physics, cs, bio, econ)"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Start  int     `kit:"flag"         help:"offset for pagination"`
	Client *Client `kit:"inject"`
}

type recentInput struct {
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func searchDocs(ctx context.Context, in searchInput, emit func(*Document) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	docs, _, err := in.Client.Search(ctx, in.Query, limit, in.Start)
	if err != nil {
		return err
	}
	for _, d := range docs {
		if err := emit(d); err != nil {
			return err
		}
	}
	return nil
}

func getDocument(ctx context.Context, in documentInput, emit func(*Document) error) error {
	d, err := in.Client.GetDocument(ctx, in.HalID)
	if err != nil {
		return err
	}
	return emit(d)
}

func searchDomain(ctx context.Context, in domainInput, emit func(*Document) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	docs, _, err := in.Client.SearchByDomain(ctx, in.Name, limit, in.Start)
	if err != nil {
		return err
	}
	for _, d := range docs {
		if err := emit(d); err != nil {
			return err
		}
	}
	return nil
}

func recentDocs(ctx context.Context, in recentInput, emit func(*Document) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	docs, err := in.Client.Recent(ctx, limit)
	if err != nil {
		return err
	}
	for _, d := range docs {
		if err := emit(d); err != nil {
			return err
		}
	}
	return nil
}

// --- URI driver: pure string functions ---

// Classify turns any accepted input into (type, id). Any non-empty string
// is treated as a document ID.
func (Domain) Classify(input string) (uriType, id string, err error) {
	id = strings.TrimSpace(input)
	if id == "" {
		return "", "", errs.Usage("empty HAL reference")
	}
	return "document", id, nil
}

// Locate returns the canonical https URL for a (type, id) pair.
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "document" {
		return "", errs.Usage("hal has no resource type %q", uriType)
	}
	return "https://hal.science/" + strings.TrimSpace(id), nil
}
