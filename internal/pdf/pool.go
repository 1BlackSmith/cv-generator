package pdf

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

var ErrClosed = errors.New("PDF renderer is closed")

type Pool struct {
	jobs       chan job
	done       chan struct{}
	timeout    time.Duration
	chromePath string
	closed     atomic.Bool
	closeOnce  sync.Once
	waitGroup  sync.WaitGroup
}

type job struct {
	ctx      context.Context
	html     []byte
	response chan result
}

type result struct {
	pdf []byte
	err error
}

type browser struct {
	ctx         context.Context
	cancel      context.CancelFunc
	allocCancel context.CancelFunc
}

type Stats struct {
	Queued   int `json:"queued"`
	Capacity int `json:"capacity"`
}

func NewPool(workers, queueSize int, timeout time.Duration, chromePath string) *Pool {
	pool := &Pool{
		jobs:       make(chan job, queueSize),
		done:       make(chan struct{}),
		timeout:    timeout,
		chromePath: chromePath,
	}
	pool.waitGroup.Add(workers)
	for range workers {
		go pool.worker()
	}
	return pool
}

func (p *Pool) Render(ctx context.Context, html []byte) ([]byte, error) {
	if p.closed.Load() {
		return nil, ErrClosed
	}
	request := job{ctx: ctx, html: html, response: make(chan result, 1)}
	select {
	case p.jobs <- request:
	case <-p.done:
		return nil, ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case output := <-request.response:
		return output.pdf, output.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (p *Pool) Stats() Stats {
	return Stats{Queued: len(p.jobs), Capacity: cap(p.jobs)}
}

func (p *Pool) Close() {
	p.closeOnce.Do(func() {
		p.closed.Store(true)
		close(p.done)
		p.waitGroup.Wait()
	})
}

func (p *Pool) worker() {
	defer p.waitGroup.Done()
	var active *browser
	defer func() {
		if active != nil {
			active.close()
		}
	}()

	for {
		var request job
		select {
		case <-p.done:
			return
		case request = <-p.jobs:
		}
		if err := request.ctx.Err(); err != nil {
			request.response <- result{err: err}
			continue
		}
		if active == nil {
			var err error
			active, err = p.startBrowser(request.ctx)
			if err != nil {
				request.response <- result{err: fmt.Errorf("start chromium: %w", err)}
				continue
			}
		}
		output, err := p.render(active.ctx, request.ctx, request.html)
		if err != nil {
			active.close()
			active = nil
		}
		request.response <- result{pdf: output, err: err}
	}
}

func (p *Pool) startBrowser(parent context.Context) (*browser, error) {
	options := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	options = append(options,
		chromedp.NoSandbox,
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-breakpad", true),
		chromedp.Flag("disable-crash-reporter", true),
		chromedp.Flag("disable-extensions", true),
		chromedp.Flag("disable-gpu", true),
	)
	if p.chromePath != "" {
		options = append(options, chromedp.ExecPath(p.chromePath))
	}
	allocatorContext, allocatorCancel := chromedp.NewExecAllocator(context.Background(), options...)
	browserContext, browserCancel := chromedp.NewContext(allocatorContext)
	started := make(chan error, 1)
	go func() { started <- chromedp.Run(browserContext) }()
	var err error
	select {
	case err = <-started:
	case <-parent.Done():
		err = parent.Err()
	case <-time.After(20 * time.Second):
		err = errors.New("chromium startup timed out")
	}
	if err != nil {
		browserCancel()
		allocatorCancel()
		return nil, err
	}
	return &browser{ctx: browserContext, cancel: browserCancel, allocCancel: allocatorCancel}, nil
}

func (p *Pool) render(browserContext, requestContext context.Context, html []byte) ([]byte, error) {
	tabContext, tabCancel := chromedp.NewContext(browserContext)
	defer tabCancel()
	tabContext, timeoutCancel := context.WithTimeout(tabContext, p.timeout)
	defer timeoutCancel()

	if deadline, ok := requestContext.Deadline(); ok {
		var cancel context.CancelFunc
		tabContext, cancel = context.WithDeadline(tabContext, deadline)
		defer cancel()
	}
	go func() {
		select {
		case <-requestContext.Done():
			tabCancel()
		case <-tabContext.Done():
		}
	}()

	var output []byte
	err := chromedp.Run(tabContext,
		chromedp.Navigate("about:blank"),
		network.Enable(),
		network.SetBlockedURLs([]string{"http://*", "https://*"}),
		chromedp.ActionFunc(func(ctx context.Context) error {
			frameTree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			return page.SetDocumentContent(frameTree.Frame.ID, string(html)).Do(ctx)
		}),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var err error
			output, _, err = page.PrintToPDF().
				WithPrintBackground(true).
				WithPreferCSSPageSize(true).
				WithGenerateTaggedPDF(true).
				Do(ctx)
			return err
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("render PDF: %w", err)
	}
	return output, nil
}

func (b *browser) close() {
	b.cancel()
	b.allocCancel()
}
