package auth

import "strings"

// automationAgents are words only a driven browser puts in its
// User-Agent: headless Chrome says so itself, and the older tools name
// themselves.
var automationAgents = []string{"HeadlessChrome", "PhantomJS", "SlimerJS", "Puppeteer", "Playwright", "Selenium"}

// isAutomated reports whether a sign-up comes from a browser that a
// program drives: the page saw the signs (navigator.webdriver and the
// like), or the browser's own name says so. Sign-up bots are cheapest to
// write with such a browser, since it runs the page's proof of work for
// them. A careful bot hides every one of these signs, so this only
// removes the cheap ones; the proof of work and the limits per network
// are what a careful bot still pays.
func isAutomated(e Entry) bool {
	if e.Automated {
		return true
	}
	for _, word := range automationAgents {
		if strings.Contains(e.UserAgent, word) {
			return true
		}
	}
	return false
}
