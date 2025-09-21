package main

import (
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var userAgents = []string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 13_4_0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:124.0) Gecko/20100101 Firefox/124.0",
	"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:124.0) Gecko/20100101 Firefox/124.0",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 13_4_0) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36 Edg/124.0.0.0",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 16_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (Linux; Android 12; Pixel 6) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36",
}

// Go 1.20+: local RNG, no global rand.Seed
var rng = rand.New(rand.NewSource(time.Now().UnixNano()))

func pickRandomUA() string { return userAgents[rng.Intn(len(userAgents))] }

// Regex for emails (basic)
var emailRegex = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)

// fetch one page and return discovered same-domain links
func crawl(page string, base *url.URL) []string {
	client := &http.Client{Timeout: 12 * time.Second}

	req, err := http.NewRequest("GET", page, nil)
	if err != nil {
		log.Printf("req err %s: %v", page, err)
		return nil
	}
	req.Header.Set("User-Agent", pickRandomUA())
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	res, err := client.Do(req)
	if err != nil {
		log.Printf("http err %s: %v", page, err)
		return nil
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK || !strings.Contains(res.Header.Get("Content-Type"), "text/html") {
		log.Printf("skip %s: status %d, content-type %q", page, res.StatusCode, res.Header.Get("Content-Type"))
		return nil
	}

	doc, err := goquery.NewDocumentFromReader(res.Body)
	if err != nil {
		log.Printf("parse err %s: %v", page, err)
		return nil
	}

	// --- Extract emails ---
	text := doc.Text()
	emails := emailRegex.FindAllString(text, -1)
	if len(emails) > 0 {
		fmt.Printf("📧 Emails found on %s:\n", page)
		for _, e := range emails {
			fmt.Println("   ", e)
		}
	}

	// --- Extract links (same domain only) ---
	found := make(map[string]struct{})
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if href == "" {
			return
		}
		u, err := url.Parse(strings.TrimSpace(href))
		if err != nil {
			return
		}
		if !u.IsAbs() {
			u = res.Request.URL.ResolveReference(u)
		}
		u.Fragment = "" // drop #… fragments
		if u.Host == base.Host && (u.Scheme == "http" || u.Scheme == "https") {
			found[u.String()] = struct{}{}
		}
	})

	out := make([]string, 0, len(found))
	for k := range found {
		out = append(out, k)
	}
	return out
}

func main() {
	startURL := "https://www.theguardian.com/"

	base, err := url.Parse(startURL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		log.Fatalf("invalid start url: %q", startURL)
	}

	worklist := make(chan []string)
	seen := make(map[string]bool)
	maxPages := 20 // safety cap
	crawled := 0

	// seed
	go func() { worklist <- []string{startURL} }()

	for list := range worklist {
		var next []string

		for _, link := range list {
			if crawled >= maxPages {
				break
			}
			if !seen[link] {
				seen[link] = true
				crawled++
				fmt.Printf("[%d/%d] %s\n", crawled, maxPages, link)
				newLinks := crawl(link, base)
				next = append(next, newLinks...)
				time.Sleep(300 * time.Millisecond) // politeness
			}
		}

		if len(next) > 0 && crawled < maxPages {
			go func(batch []string) { worklist <- batch }(next)
		} else {
			close(worklist)
		}
	}

	fmt.Printf("Done. Crawled %d page(s).\n", crawled)
}
