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
	mu       sync.Mutex
	build    func(dateStr string) ([]domain.EPUBBook, error)
	packer   domain.EPUBPacker
	calls    int
	lastCall buildCall
}

func (b *fakeEPUBBuilder) NewPacker(ctx context.Context, dateStr string, language domain.KindleLanguage) (domain.EPUBPacker, error) {
	b.mu.Lock()
	b.calls++
	b.lastCall = buildCall{dateStr: dateStr, language: language}
	b.mu.Unlock()

	if b.packer != nil {
		return b.packer, nil
	}

	return &fakeEPUBPacker{builder: b, dateStr: dateStr}, nil
}

type fakeEPUBPacker struct {
	builder *fakeEPUBBuilder
	dateStr string
	books   []domain.EPUBBook
}

func (p *fakeEPUBPacker) AddArticle(ctx context.Context, article domain.KindleArticle) error {
	if err := ctx.Err(); err != nil {
		return err
	}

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

	books, err := hook(p.dateStr)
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
	onAdd    func(id string)
	onFinish func()
	onRead   func(index int)
	onClose  func()
	books    []domain.EPUBBook
	closed   bool
}

func (p *boundedStreamPacker) AddArticle(ctx context.Context, article domain.KindleArticle) error {
	if p.onAdd != nil {
		p.onAdd(article.ID)
	}

	return nil
}

func (p *boundedStreamPacker) Finish(ctx context.Context) (int, error) {
	if p.onFinish != nil {
		p.onFinish()
	}

	return len(p.books), nil
}

func (p *boundedStreamPacker) ReadBook(ctx context.Context, index int) (domain.EPUBBook, error) {
	book := p.books[index]
	p.books[index] = domain.EPUBBook{}
	if p.onRead != nil {
		p.onRead(index)
	}

	return book, nil
}

func (p *boundedStreamPacker) Close() error {
	p.closed = true
	if p.onClose != nil {
		p.onClose()
	}

	return nil
}
