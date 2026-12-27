package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/go-rod/stealth"
)

type Item struct {
	Title string `json:"title"`
	Link  string `json:"link"`
}

func main() {
	query := "golang web scraping colly"
	pages := 3

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true),  // <-- no window at all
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

	for p := 0; p < pages; p++ {
		u := fmt.Sprintf("https://www.google.com/search?q=%s&hl=en&start=%d",
			url.QueryEscape(query), p*10)

		var items []Item
		var loc string
		err := chromedp.Run(ctx,
			chromedp.Navigate(u),
			chromedp.Sleep(2*time.Second),
			chromedp.Evaluate(stealth.JS, nil),
			chromedp.Navigate(u),
			chromedp.Location(&loc),
		)
		if err != nil {
			panic(err)
		}

		if strings.Contains(loc, "/sorry/") {
			// No human can solve the CAPTCHA in headless mode.
			// Just log and skip this page instead of waiting 30s.
			fmt.Println("CAPTCHA detected on page", p+1, "- skipping")
			continue
		}

		err = chromedp.Run(ctx, chromedp.Evaluate(`
			Array.from(document.querySelectorAll('a:has(h3)')).map(a => ({
				title: a.querySelector('h3').innerText,
				link: a.href
			}))`, &items))
		if err != nil {
			panic(err)
		}

		fmt.Printf("--- page %d ---\n", p+1)
		for _, it := range items {
			fmt.Println(it.Title, "->", it.Link)
		}
		time.Sleep(3 * time.Second)
	}
}