package meta

import (
	"context"
	"html"
	"log"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"poruneko/internal/model"
	"poruneko/internal/netx"
)

var (
	fanzaHeaders = map[string]string{"Cookie": "age_check_done=1"}
	reFanzaTitle = regexp.MustCompile(`class="tileListTtl__txt">\s*<a href="[^"]*cid=(d_\d+)[^"]*"[^>]*>([\s\S]*?)</a>`)
	reFanzaMaker = regexp.MustCompile(`class="tileListTtl__txt--author">\s*<a [^>]*>([\s\S]*?)</a>`)
	// the "作者" (author) field in the product page's info (links separated by / if several)
	reFanzaAuthors = regexp.MustCompile(`informationList__ttl">作者</dt>\s*<dd[^>]*>([\s\S]*?)</dd>`)
	reLinkText     = regexp.MustCompile(`<a [^>]*>([^<]+)</a>`)
	// the circle name and the title on a product page
	reFanzaCircle = regexp.MustCompile(`class="circleName__txt">([^<]+)</a>`)
	reFanzaH1     = regexp.MustCompile(`<h1 class="productTitle__txt">([\s\S]*?)</h1>`)
	// FANZA Books (e-books): a search result item, and the title, authors and URL on a product page
	reFanzaBookCID        = regexp.MustCompile(`data-content-id="([^"]+)"`)
	reFanzaBookURL        = regexp.MustCompile(`<a href="(https://book\.dmm\.co\.jp/product/[^"]+)"`)
	reFanzaBookTitle      = regexp.MustCompile(`class="m-boxSearchListTmb__ttl">([\s\S]*?)</span>`)
	reFanzaBookAuthors    = regexp.MustCompile(`class="m-boxSearchListTmbInfo__authorTxt[^"]*">([\s\S]*?)</span>`)
	reFanzaBookOGTitle    = regexp.MustCompile(`<meta property="og:title" content="([^"]*)"`)
	reFanzaBookAuthorLink = regexp.MustCompile(`data-testid="author-link"[^>]*>([^<]+)</a>`)
	reCanonical           = regexp.MustCompile(`<link rel="canonical" href="([^"]+)"`)
)

func fanzaDetailURL(cid string) string {
	return "https://www.dmm.co.jp/dc/doujin/-/detail/=/cid=" + cid + "/"
}

// fanzaBookDetailURL redirects to the product page (whose URL also has a series ID)
func fanzaBookDetailURL(cid string) string {
	return "https://book.dmm.co.jp/detail/" + cid + "/"
}

// SearchFanza searches FANZA Doujin and FANZA Books (e-books, for commercial works) by title and merges the results
func SearchFanza(ctx context.Context, title string) ([]model.CreatorCandidate, error) {
	var doujin, books []model.CreatorCandidate
	var errDoujin, errBooks error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); doujin, errDoujin = searchFanzaDoujin(ctx, title) }()
	go func() { defer wg.Done(); books, errBooks = searchFanzaBooks(ctx, title) }()
	wg.Wait()
	if errDoujin != nil && errBooks != nil {
		return nil, errDoujin
	}
	if errDoujin != nil {
		log.Printf("[meta] fanza doujin search failed: %v", errDoujin)
	}
	if errBooks != nil {
		log.Printf("[meta] fanza books search failed: %v", errBooks)
	}
	out := append(doujin, books...)
	sortByScore(out)
	return out, nil
}

// searchFanzaDoujin scrapes the FANZA Doujin search results page.
// The results only have circle names, so the product pages of the top candidates are opened to fill in the "作者" (author)
// (many products have no author registered).
func searchFanzaDoujin(ctx context.Context, title string) ([]model.CreatorCandidate, error) {
	u := "https://www.dmm.co.jp/dc/doujin/-/list/narrow/=/word=" + url.PathEscape(title) + "/"
	res, err := netx.Get(ctx, u, &netx.Opts{Headers: fanzaHeaders, Timeout: 45 * time.Second})
	if err != nil {
		// 404 when nothing matches
		if netx.IsStatus(err, 404) {
			return []model.CreatorCandidate{}, nil
		}
		return nil, err
	}
	items := strings.Split(string(res.Body), `<li class="productList__item">`)
	out := []model.CreatorCandidate{}
	for _, it := range items[1:min(len(items), 41)] {
		t := reFanzaTitle.FindStringSubmatch(it)
		if t == nil {
			continue
		}
		pt := strings.TrimSpace(html.UnescapeString(t[2]))
		c := model.CreatorCandidate{
			Source:       "fanza",
			ProductID:    t[1],
			ProductTitle: pt,
			URL:          fanzaDetailURL(t[1]),
			Artists:      []string{},
			Score:        Similarity(title, pt),
		}
		if m := reFanzaMaker.FindStringSubmatch(it); m != nil {
			c.Circle = strings.TrimSpace(html.UnescapeString(m[1]))
		}
		out = append(out, c)
	}
	sortByScore(out)
	if len(out) > 8 {
		out = out[:8]
	}
	netx.ParallelEach(out[:min(3, len(out))], 3, func(i int, c model.CreatorCandidate) {
		if names, err := fanzaAuthors(ctx, c.ProductID); err == nil {
			out[i].Artists = names
		}
	})
	return out, nil
}

// searchFanzaBooks scrapes the FANZA Books (adult e-book) search results page.
// The results already list the authors. The circle is left empty: books are commercial works and their
// maker is a publisher, not a circle (as with DLsite BJ products)
func searchFanzaBooks(ctx context.Context, title string) ([]model.CreatorCandidate, error) {
	u := "https://book.dmm.co.jp/search/?floor=Abook&searchstr=" + url.QueryEscape(title)
	res, err := netx.Get(ctx, u, &netx.Opts{Headers: fanzaHeaders, Timeout: 45 * time.Second})
	if err != nil {
		return nil, err
	}
	items := strings.Split(string(res.Body), `<li class="m-boxSearchBookProduct__item"`)
	out := []model.CreatorCandidate{}
	for _, it := range items[1:min(len(items), 41)] {
		id := reFanzaBookCID.FindStringSubmatch(it)
		t := reFanzaBookTitle.FindStringSubmatch(it)
		if id == nil || t == nil {
			continue
		}
		pt := strings.TrimSpace(html.UnescapeString(t[1]))
		c := model.CreatorCandidate{
			Source:       "fanza",
			ProductID:    id[1],
			ProductTitle: pt,
			URL:          fanzaBookDetailURL(id[1]),
			Artists:      []string{},
			Score:        Similarity(title, CleanTitle(pt)), // drop notes like 【単話】
		}
		if m := reFanzaBookURL.FindStringSubmatch(it); m != nil {
			c.URL = m[1]
		}
		if m := reFanzaBookAuthors.FindStringSubmatch(it); m != nil {
			c.Artists = linkTexts(m[1])
		}
		out = append(out, c)
	}
	sortByScore(out)
	if len(out) > 8 {
		out = out[:8]
	}
	return out, nil
}

// fanzaBookDetail reads a FANZA Books product page
func fanzaBookDetail(ctx context.Context, cid string) (*fanzaProduct, string, error) {
	res, err := netx.Get(ctx, fanzaBookDetailURL(cid), &netx.Opts{Headers: fanzaHeaders, Timeout: 45 * time.Second})
	if err != nil {
		return nil, "", err
	}
	p := &fanzaProduct{authors: []string{}}
	if m := reFanzaBookOGTitle.FindSubmatch(res.Body); m != nil {
		p.title = strings.TrimSpace(html.UnescapeString(string(m[1])))
	}
	var names []string
	for _, a := range reFanzaBookAuthorLink.FindAllSubmatch(res.Body, -1) {
		names = append(names, html.UnescapeString(string(a[1])))
	}
	p.authors = uniq(names)
	u := fanzaBookDetailURL(cid)
	if m := reCanonical.FindSubmatch(res.Body); m != nil {
		u = string(m[1])
	}
	return p, u, nil
}

// linkTexts returns the texts of the links in s
func linkTexts(s string) []string {
	var names []string
	for _, a := range reLinkText.FindAllStringSubmatch(s, -1) {
		names = append(names, html.UnescapeString(a[1]))
	}
	return uniq(names)
}

// fanzaProduct is what a product page tells
type fanzaProduct struct {
	title   string
	circle  string
	authors []string // the "作者" (author) field (empty if none)
}

// fanzaDetail reads a product page
func fanzaDetail(ctx context.Context, cid string) (*fanzaProduct, error) {
	res, err := netx.Get(ctx, fanzaDetailURL(cid), &netx.Opts{Headers: fanzaHeaders, Timeout: 45 * time.Second})
	if err != nil {
		return nil, err
	}
	text := func(re *regexp.Regexp) string {
		if m := re.FindSubmatch(res.Body); m != nil {
			return strings.TrimSpace(html.UnescapeString(reTagsAny.ReplaceAllString(string(m[1]), "")))
		}
		return ""
	}
	p := &fanzaProduct{title: text(reFanzaH1), circle: text(reFanzaCircle), authors: []string{}}
	if m := reFanzaAuthors.FindSubmatch(res.Body); m != nil {
		p.authors = linkTexts(string(m[1]))
	}
	return p, nil
}

// fanzaAuthors reads the "作者" (author) from a product page (empty if none)
func fanzaAuthors(ctx context.Context, cid string) ([]string, error) {
	p, err := fanzaDetail(ctx, cid)
	if err != nil {
		return nil, err
	}
	return p.authors, nil
}
