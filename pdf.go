package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// pdfTimeout limits how long Chrome may take to load and print a document.
const pdfTimeout = 60 * time.Second

type pdfOptions struct {
	// Margin is the width of the four page margins in inches.
	Margin float64
	// Outline embeds the document outline (bookmarks) of the headings.
	Outline bool
	// Header is the HTML template that Chrome prints in the top margin of the
	// pages. Without it there is no header.
	Header string
	// Footer is the HTML template that Chrome prints in the bottom margin of
	// the pages. Without it there is no footer.
	Footer string
	// OnLoad is called with the meta tags of the loaded document before it is
	// printed and may change the options. It is optional.
	OnLoad func(meta map[string]string, opts *pdfOptions) error
}

// metaTagsScript returns the contents of the meta tags by their names in lower
// case. If a name is repeated, the first meta tag wins.
const metaTagsScript = `Object.fromEntries([...document.querySelectorAll("meta[name]")].reverse()
	.map(meta => [meta.name.trim().toLowerCase(), meta.content.trim()]))`

// emptyPageTemplate is a header or footer template that prints nothing.
const emptyPageTemplate = "<span></span>"

// overlayDirs is a file system of several directories. A file is opened from
// the first directory that contains it.
type overlayDirs []http.Dir

func (dirs overlayDirs) Open(name string) (http.File, error) {
	var firstErr error
	for _, dir := range dirs {
		file, err := dir.Open(name)
		if err == nil {
			return file, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return nil, firstErr
}

// filesHandler serves the files of the directories.
func filesHandler(dirs []string) http.Handler {
	var overlay overlayDirs
	for _, dir := range dirs {
		overlay = append(overlay, http.Dir(dir))
	}
	return http.FileServer(overlay)
}

// documentHandler serves the HTML document at the URL path and everything
// else with the given handler, so that the relative URIs of the document are
// resolved by it.
func documentHandler(document []byte, path string, files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(document)
	})
}

// pdfPrinter lets a headless Chrome print documents. The documents are served
// by a temporary web server that is reachable from this machine only, on a
// free port chosen by the operating system. The web server and the browser are
// started with the first document and serve all following ones.
type pdfPrinter struct {
	host          string
	server        *http.Server
	browser       context.Context
	cancelBrowser context.CancelFunc

	mu      sync.Mutex
	handler http.Handler
}

// start starts the web server and the browser.
func (p *pdfPrinter) start() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("starting the web server: %w", err)
	}
	p.host = listener.Addr().String()
	p.server = &http.Server{Handler: http.HandlerFunc(p.serveHTTP)}
	log.Printf("Starting web server on http://%s", p.host)
	go func() { _ = p.server.Serve(listener) }()

	p.browser, p.cancelBrowser = chromedp.NewContext(context.Background())
	// The browser lives as long as the context of the first call, so it is
	// started before any timeout is applied.
	if err := chromedp.Do(p.browser); err != nil {
		p.Close()
		return fmt.Errorf("starting Chrome: %w", err)
	}
	return nil
}

// serveHTTP serves the request with the handler of the current document.
func (p *pdfPrinter) serveHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	handler := p.handler
	p.mu.Unlock()
	if handler == nil {
		http.NotFound(w, r)
		return
	}
	handler.ServeHTTP(w, r)
}

// Close stops the browser and the web server. It does nothing if they were
// never started.
func (p *pdfPrinter) Close() {
	if p.cancelBrowser != nil {
		p.cancelBrowser()
		p.cancelBrowser = nil
	}
	if p.server != nil {
		_ = p.server.Close()
		p.server = nil
	}
}

// print prints the page at the URL path of the handler. The path is not
// escaped.
func (p *pdfPrinter) print(handler http.Handler, path string, opts pdfOptions) ([]byte, error) {
	if p.server == nil {
		if err := p.start(); err != nil {
			return nil, err
		}
	}
	p.mu.Lock()
	p.handler = handler
	p.mu.Unlock()

	// Every document is printed in a new tab of the browser.
	ctx, cancel := chromedp.NewContext(p.browser)
	defer cancel()
	if err := chromedp.Do(ctx); err != nil {
		return nil, fmt.Errorf("opening a tab: %w", err)
	}
	ctx, cancelTimeout := context.WithTimeout(ctx, pdfTimeout)
	defer cancelTimeout()

	// The page is printed when its network has been idle for a moment and not
	// at the load event, because scripts like Mermaid fetch further modules
	// and render the diagrams after the page has loaded.
	lifecycle := chromedp.Events(ctx, page.LifecycleEvent)
	pageURL := "http://" + p.host + (&url.URL{Path: path}).EscapedPath()
	navigation, err := chromedp.Call(ctx, page.Navigate, page.NavigateParams{URL: pageURL})
	if err != nil {
		return nil, fmt.Errorf("loading the document: %w", err)
	}
	if navigation.ErrorText != "" {
		return nil, fmt.Errorf("loading the document: %s", navigation.ErrorText)
	}
	for event, err := range lifecycle {
		if err != nil {
			return nil, fmt.Errorf("waiting for the document to load: %w", err)
		}
		if event.LoaderID == navigation.LoaderID && event.Name == "networkIdle" {
			break
		}
	}

	if opts.OnLoad != nil {
		meta, err := chromedp.Run(ctx, chromedp.Evaluate[map[string]string](metaTagsScript))
		if err != nil {
			return nil, fmt.Errorf("reading the meta tags: %w", err)
		}
		if err := opts.OnLoad(meta, &opts); err != nil {
			return nil, err
		}
	}

	printOptions := []chromedp.PDFOption{
		// The default paper size, a stylesheet can set another one with the
		// CSS rule @page.
		chromedp.PDFPaper(chromedp.PaperA4),
		chromedp.PDFMargin(opts.Margin),
		chromedp.PDFPrintBackground(),
		chromedp.PDFPreferCSSPageSize(),
		chromedp.PDFStream(),
	}
	if opts.Outline {
		printOptions = append(printOptions, chromedp.PDFOutlineAndTagged())
	}
	if opts.Header != "" || opts.Footer != "" {
		// If only one of the templates is given, Chrome prints its own header
		// or footer instead of the other one.
		printOptions = append(printOptions,
			chromedp.PDFHeaderTemplate(cmp.Or(opts.Header, emptyPageTemplate)),
			chromedp.PDFFooterTemplate(cmp.Or(opts.Footer, emptyPageTemplate)),
		)
	}
	pdf, err := chromedp.Run(ctx, chromedp.PrintToPDF(printOptions...))
	if err != nil {
		return nil, fmt.Errorf("printing the document: %w", err)
	}
	return pdf, nil
}
