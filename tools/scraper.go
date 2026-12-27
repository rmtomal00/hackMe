package tools

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/go-rod/stealth"
	"golang.org/x/net/html"
)

type Item struct {
	Title string `json:"title"`
	Link  string `json:"link"`
}

func GetDataFromOnline(query string) []Item {
	pages := 3
	if query == "" {
		return nil
	}
	stop := ShowProcess("Searching")
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true),   // <-- no window at all
		chromedp.Flag("no-sandbox", true), // required on most Linux servers
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("disable-dev-shm-usage", true), // avoids /dev/shm crashes
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"),
	)
	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var itemes []Item
	for p := range pages {
		// DuckDuckGo's HTML endpoint is server-rendered and does not throw a
		// CAPTCHA at automated clients the way Google's /sorry/ page does.
		// Results paginate by a start-offset ("s"), ~30 results per page.
		u := fmt.Sprintf("https://html.duckduckgo.com/html/?q=%s&s=%d&kl=us-en",
			url.QueryEscape(query), p*30)

		if err := chromedp.Do(ctx,
			chromedp.Navigate(u),
			chromedp.Sleep(2*time.Second),
			chromedp.Evaluate[chromedp.Void](stealth.JS),
		); err != nil {
			panic(err)
		}

		loc, err := chromedp.Run(ctx, chromedp.Location())
		if err != nil {
			panic(err)
		}

		// Rate-limit / anomaly guard: DDG redirects to an error page or shows
		// an anomaly notice instead of results.
		if strings.Contains(loc, "/sorry/") || strings.Contains(loc, "anomaly") {
			fmt.Println("search blocked (rate limited) on page", p+1, "- stopping")
			break
		}

		// result__a holds each organic result. DDG wraps the real URL in a
		// redirect (/l/?uddg=<encoded>); unwrap it back to the target URL.
		items, err := chromedp.Run(ctx, chromedp.Evaluate[[]Item](`
			Array.from(document.querySelectorAll('a.result__a')).map(a => {
				let link = a.href;
				try {
					const u = new URL(a.href, location.href);
					const uddg = u.searchParams.get('uddg');
					if (uddg) link = uddg;
				} catch (e) {}
				return { title: a.innerText, link: link };
			})`))
		if err != nil {
			panic(err)
		}
		if len(items) == 0 {
			// No more results (or an unexpected layout) - nothing to page to.
			break
		}
		itemes = append(itemes, items...)
		time.Sleep(3 * time.Second)
	}

	stop()
	if len(itemes) <= 0 {
		return nil
	}
	return itemes
}

// GetDataFromUrl loads a page in the headless browser and returns only its
// readable text. Scripts, styles and ad-like blocks are dropped. Every
// hyperlink is rendered inline as [text, absolute-url].
func GetDataFromUrl(pageURL string) string {
	if strings.TrimSpace(pageURL) == "" {
		return ""
	}
	stop := ShowProcess("Reading")
	defer stop()

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"),
	)
	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 1*time.Minute)
	defer cancel()

	if err := chromedp.Do(ctx,
		chromedp.Navigate(pageURL),
		chromedp.Sleep(2*time.Second),
		chromedp.Evaluate[chromedp.Void](stealth.JS),
	); err != nil {
		fmt.Println("load error:", err.Error())
		return ""
	}

	rawHTML, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.documentElement.outerHTML`))
	if err != nil {
		fmt.Println("read error:", err.Error())
		return ""
	}

	return htmlToText(rawHTML, pageURL)
}

// skipTags are elements whose whole subtree carries no readable content.
var skipTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "head": true,
	"iframe": true, "svg": true, "template": true, "canvas": true,
	"object": true, "embed": true, "nav": true, "footer": true,
	"aside": true,
}

// blockTags cause a line break so the extracted text keeps some structure.
var blockTags = map[string]bool{
	"p": true, "div": true, "br": true, "li": true, "tr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"section": true, "article": true, "header": true, "ul": true,
	"ol": true, "table": true, "blockquote": true, "pre": true,
}

// adKeywords mark nodes (by id/class) that are almost certainly ads or chrome.
var adKeywords = []string{"ad-", "-ad", "advert", "banner", "sponsor",
	"promo", "cookie", "popup", "newsletter", "social", "share"}

func htmlToText(rawHTML, base string) string {
	doc, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return ""
	}
	baseURL, _ := url.Parse(base)

	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			b.WriteString(n.Data)
			return
		case html.ElementNode:
			tag := strings.ToLower(n.Data)
			if skipTags[tag] || looksLikeAd(n) {
				return
			}
			if tag == "a" {
				if href := absHref(n, baseURL); href != "" {
					text := strings.Join(strings.Fields(nodeText(n)), " ")
					if text == "" {
						text = href
					}
					fmt.Fprintf(&b, " [%s, %s] ", text, href)
					return
				}
			}
			if tag == "td" || tag == "th" {
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
				b.WriteString("\t") // keep columns apart on the row
				return
			}
			if blockTags[tag] {
				b.WriteString("\n")
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			if blockTags[tag] {
				b.WriteString("\n")
			}
			return
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
	}
	walk(doc)

	return cleanText(b.String())
}

// nodeText returns the concatenated text of a node's subtree.
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// absHref reads a link's href and resolves it to an absolute URL.
func absHref(n *html.Node, base *url.URL) string {
	for _, a := range n.Attr {
		if strings.ToLower(a.Key) != "href" {
			continue
		}
		href := strings.TrimSpace(a.Val)
		if href == "" || strings.HasPrefix(href, "#") ||
			strings.HasPrefix(href, "javascript:") {
			return ""
		}
		if base != nil {
			if ref, err := url.Parse(href); err == nil {
				return base.ResolveReference(ref).String()
			}
		}
		return href
	}
	return ""
}

// looksLikeAd reports whether a node's id/class smells like an ad or chrome.
func looksLikeAd(n *html.Node) bool {
	for _, a := range n.Attr {
		k := strings.ToLower(a.Key)
		if k != "id" && k != "class" {
			continue
		}
		v := strings.ToLower(a.Val)
		for _, kw := range adKeywords {
			if strings.Contains(v, kw) {
				return true
			}
		}
	}
	return false
}

// cleanText collapses runaway whitespace into a readable block.
func cleanText(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	blank := 0
	for _, ln := range lines {
		// Collapse runs of spaces but keep tabs so table columns stay apart.
		var cells []string
		for _, cell := range strings.Split(ln, "\t") {
			cells = append(cells, strings.Join(strings.Fields(cell), " "))
		}
		ln = strings.TrimRight(strings.Join(cells, "\t"), "\t")
		if ln == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
