package worker

import (
	"context"
	"errors"
	"github.com/eternasuno/lantern/internal/domain"
	"sync"
)

type fakeWebpageExtractor struct {
	mu      sync.Mutex
	calls   []string
	extract func(ctx context.Context, url domain.NormalizedURL) (domain.ExtractedArticle, error)
}

func (f *fakeWebpageExtractor) ExtractWebpage(ctx context.Context, url domain.NormalizedURL) (domain.ExtractedArticle, error) {
	f.mu.Lock()
	f.calls = append(f.calls, url.Raw())
	hook := f.extract
	f.mu.Unlock()

	if hook == nil {
		return domain.ExtractedArticle{}, errors.New("unexpected webpage extraction")
	}

	return hook(ctx, url)
}

func (f *fakeWebpageExtractor) callList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

type buildCall struct {
	dateStr  string
	language domain.KindleLanguage
	articles []domain.KindleArticle
}

type fakeEPUBBuilder struct {
	mu        sync.Mutex
	build     func(ctx context.Context, dateStr string, articles []domain.KindleArticle) ([]domain.EPUBBook, error)
	newPacker func(ctx context.Context, dateStr string) (domain.EPUBPacker, error)
	calls     int
	lastCall  buildCall
}

func (b *fakeEPUBBuilder) NewPacker(ctx context.Context, dateStr string, language domain.KindleLanguage) (domain.EPUBPacker, error) {
	b.mu.Lock()
	b.calls++
	b.lastCall = buildCall{dateStr: dateStr, language: language}
	custom := b.newPacker
	b.mu.Unlock()

	if custom != nil {
		return custom(ctx, dateStr)
	}

	return &fakeEPUBPacker{builder: b, dateStr: dateStr}, nil
}

type fakeEPUBPacker struct {
	builder  *fakeEPUBBuilder
	dateStr  string
	articles []domain.KindleArticle
	books    []domain.EPUBBook
	closed   bool
}

func (p *fakeEPUBPacker) AddArticle(ctx context.Context, article domain.KindleArticle) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	p.articles = append(p.articles, article)
	p.builder.mu.Lock()
	p.builder.lastCall.articles = append(p.builder.lastCall.articles, article)
	p.builder.mu.Unlock()

	return nil
}

func (p *fakeEPUBPacker) Finish(ctx context.Context) (int, error) {
	p.builder.mu.Lock()
	hook := p.builder.build
	p.builder.mu.Unlock()

	if hook == nil {
		return 0, nil
	}

	books, err := hook(ctx, p.dateStr, append([]domain.KindleArticle(nil), p.articles...))
	if err != nil {
		return 0, err
	}

	p.books = append([]domain.EPUBBook(nil), books...)

	return len(p.books), nil
}

func (p *fakeEPUBPacker) ReadBook(ctx context.Context, index int) (domain.EPUBBook, error) {
	if err := ctx.Err(); err != nil {
		return domain.EPUBBook{}, err
	}

	book := p.books[index]
	p.books[index] = domain.EPUBBook{}

	return book, nil
}

func (p *fakeEPUBPacker) Close() error {
	p.closed = true
	p.articles = nil
	p.books = nil

	return nil
}

func (b *fakeEPUBBuilder) callCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.calls
}

func (b *fakeEPUBBuilder) captured() buildCall {
	b.mu.Lock()
	defer b.mu.Unlock()

	return buildCall{dateStr: b.lastCall.dateStr, language: b.lastCall.language, articles: append([]domain.KindleArticle(nil), b.lastCall.articles...)}
}

type sentMail struct {
	delivery domain.KindleDelivery
	book     domain.EPUBBook
}

type fakeMailSender struct {
	mu   sync.Mutex
	send func(ctx context.Context, delivery domain.KindleDelivery, book domain.EPUBBook) error
	sent []sentMail
}

func (m *fakeMailSender) SendEPUB(ctx context.Context, delivery domain.KindleDelivery, book domain.EPUBBook) error {
	m.mu.Lock()
	m.sent = append(m.sent, sentMail{delivery: delivery, book: book})
	hook := m.send
	m.mu.Unlock()

	if hook == nil {
		return nil
	}

	return hook(ctx, delivery, book)
}

func (m *fakeMailSender) sentList() []sentMail {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]sentMail(nil), m.sent...)
}

type boundedStreamPacker struct {
	mu           sync.Mutex
	onAdd        func(id string)
	onFinish     func()
	onRead       func(index int)
	onClose      func()
	liveArticles int
	maxArticles  int
	liveBooks    int
	maxBooks     int
	books        []domain.EPUBBook
	closed       bool
}

func (p *boundedStreamPacker) AddArticle(ctx context.Context, article domain.KindleArticle) error {
	p.mu.Lock()
	p.liveArticles++
	if p.liveArticles > p.maxArticles {
		p.maxArticles = p.liveArticles
	}

	onAdd := p.onAdd
	p.mu.Unlock()

	if onAdd != nil {
		onAdd(article.ID)
	}

	// Simulate streaming packer consuming and discarding the body immediately.
	p.mu.Lock()
	p.liveArticles--
	p.mu.Unlock()

	return nil
}

func (p *boundedStreamPacker) Finish(ctx context.Context) (int, error) {
	p.mu.Lock()
	onFinish := p.onFinish
	n := len(p.books)
	p.mu.Unlock()

	if onFinish != nil {
		onFinish()
	}

	return n, nil
}

func (p *boundedStreamPacker) ReadBook(ctx context.Context, index int) (domain.EPUBBook, error) {
	p.mu.Lock()
	p.liveBooks++
	if p.liveBooks > p.maxBooks {
		p.maxBooks = p.liveBooks
	}

	book := p.books[index]
	p.books[index] = domain.EPUBBook{}
	onRead := p.onRead
	p.mu.Unlock()

	if onRead != nil {
		onRead(index)
	}

	return book, nil
}

func (p *boundedStreamPacker) markBookSent() {
	p.mu.Lock()
	p.liveBooks--
	p.mu.Unlock()
}

func (p *boundedStreamPacker) Close() error {
	p.mu.Lock()
	p.closed = true
	onClose := p.onClose
	p.mu.Unlock()

	if onClose != nil {
		onClose()
	}

	return nil
}
