package static

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"slices"
)

// brandName is the site's name in the home page's structured data.
const brandName = "Drift"

// headEnd is where the home page's extra head tags go.
var headEnd = []byte("</head>")

// Option changes how a Server is set up.
type Option func(*Server)

// WithPublicURL gives the site's own address (https://example.com), which
// the home page needs for its canonical link. The repo is public and the
// address is not in it, so it cannot be written into index.html.
func WithPublicURL(publicURL string) Option {
	return func(s *Server) { s.publicURL = publicURL }
}

// isHomePage: name is the address of the home page.
func isHomePage(name string) bool {
	return name == "/" || name == "/"+pageName
}

// withSiteHead adds to the home page what search engines read to know
// whose page it is: Organization and WebSite structured data, and, when
// publicURL is set, the canonical link and their url. The Host header is
// never used for these: anyone can point a domain at the server, and the
// page would then name that domain as its own (internal/site has the same
// rule). A page with no </head> is returned as it is.
func withSiteHead(page []byte, publicURL string) ([]byte, error) {
	at := bytes.Index(page, headEnd)
	if at < 0 {
		return page, nil
	}
	ld, err := json.Marshal(siteGraph(publicURL))
	if err != nil {
		return nil, fmt.Errorf("encode home structured data: %w", err)
	}
	var tags bytes.Buffer
	if publicURL != "" {
		tags.WriteString(`<link rel="canonical" href="` + html.EscapeString(publicURL+"/") + `">` + "\n")
	}
	// json.Marshal escapes <, > and &, so the data cannot close its tag.
	tags.WriteString(`<script type="application/ld+json">`)
	tags.Write(ld)
	tags.WriteString("</script>\n")
	return slices.Concat(page[:at], tags.Bytes(), page[at:]), nil
}

// siteEntity is one schema.org thing that stands for the site. Only what
// is true today is in it: there is no logo file and no social profile.
type siteEntity struct {
	Type string `json:"@type"`
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

type siteGraphLD struct {
	Context string       `json:"@context"`
	Graph   []siteEntity `json:"@graph"`
}

// siteGraph names the site and who runs it, with their address when
// publicURL is set.
func siteGraph(publicURL string) siteGraphLD {
	url := ""
	if publicURL != "" {
		url = publicURL + "/"
	}
	return siteGraphLD{
		Context: "https://schema.org",
		Graph: []siteEntity{
			{Type: "Organization", Name: brandName, URL: url},
			{Type: "WebSite", Name: brandName, URL: url},
		},
	}
}
