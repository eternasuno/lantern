package epub

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestPackerSpoolCleanupOnSuccessFailureAndCancel(t *testing.T) {
	t.Parallel()

	t.Run("success removes spool files", func(t *testing.T) {
		t.Parallel()

		builder := newTestBuilder(testConfig{MaxEPUBBytes: 200 * 1024})
		spool := builder.spool.(*memSpool)
		packer, err := builder.NewPacker(context.Background(), "2026-03-15", domain.KindleLanguageChinese)
		if err != nil {
			t.Fatalf("NewPacker() error = %v", err)
		}
		defer func() { _ = packer.Close() }()

		for i := range 4 {
			err := packer.AddArticle(context.Background(), domain.KindleArticle{
				ID:       fmt.Sprintf("a-%d", i+1),
				Title:    fmt.Sprintf("篇 %d", i+1),
				HTMLBody: "<p>" + randomText(t, 100*1024) + "</p>",
			})
			if err != nil {
				t.Fatalf("AddArticle(%d) error = %v", i, err)
			}
		}

		count, err := packer.Finish(context.Background())
		if err != nil {
			t.Fatalf("Finish() error = %v", err)
		}
		if count != 2 {
			t.Fatalf("Finish() count = %d, want 2", count)
		}

		if len(spool.files) != 2 {
			t.Fatalf("spool files after Finish = %d, want 2", len(spool.files))
		}

		for i := range count {
			book, err := packer.ReadBook(context.Background(), i)
			if err != nil {
				t.Fatalf("ReadBook(%d) error = %v", i, err)
			}
			if len(book.Data) == 0 {
				t.Fatalf("ReadBook(%d) returned empty data", i)
			}
		}

		if len(spool.opened) != count || !slices.Equal(spool.opened, spool.removed) || len(spool.files) != 0 {
			t.Fatalf("ReadBook spool lifecycle: opened %v, removed %v, %d files left", spool.opened, spool.removed, len(spool.files))
		}

		if err := packer.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}

		if len(spool.files) != 0 {
			t.Fatalf("leftover spool files after success: %d", len(spool.files))
		}
	})

	t.Run("oversize text-only failure cleans up prior spool files", func(t *testing.T) {
		t.Parallel()

		builder := newTestBuilder(testConfig{MaxEPUBBytes: 64 * 1024})
		spool := builder.spool.(*memSpool)
		packer, err := builder.NewPacker(context.Background(), "2026-03-15", domain.KindleLanguageChinese)
		if err != nil {
			t.Fatalf("NewPacker() error = %v", err)
		}

		if err := packer.AddArticle(context.Background(), domain.KindleArticle{
			ID:       "ok-1",
			Title:    "正常文章",
			HTMLBody: "<p>" + randomText(t, 40*1024) + "</p>",
		}); err != nil {
			t.Fatalf("AddArticle(ok) error = %v", err)
		}

		addErr := packer.AddArticle(context.Background(), domain.KindleArticle{
			ID:       "too-big",
			Title:    "超大纯文本",
			HTMLBody: "<p>" + randomText(t, 128*1024) + "</p>",
		})
		if addErr == nil || !strings.Contains(addErr.Error(), "even without images") {
			t.Fatalf("AddArticle(too-big) error = %v, want even without images oversize error", addErr)
		}

		if err := packer.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}

		if len(spool.files) != 0 {
			t.Fatalf("leftover spool files after failure: %d", len(spool.files))
		}
	})

	t.Run("context cancel cleans up spool files", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		builder := newTestBuilder(testConfig{MaxEPUBBytes: 128 * 1024})
		spool := builder.spool.(*memSpool)
		packer, err := builder.NewPacker(ctx, "2026-03-15", domain.KindleLanguageChinese)
		if err != nil {
			t.Fatalf("NewPacker() error = %v", err)
		}

		if err := packer.AddArticle(ctx, domain.KindleArticle{
			ID:       "ok-1",
			Title:    "第一篇",
			HTMLBody: "<p>" + randomText(t, 32*1024) + "</p>",
		}); err != nil {
			t.Fatalf("AddArticle() error = %v", err)
		}

		cancel()
		if err := packer.AddArticle(ctx, domain.KindleArticle{
			ID:       "canceled-2",
			Title:    "第二篇",
			HTMLBody: "<p>hello</p>",
		}); !errors.Is(err, context.Canceled) {
			t.Fatalf("AddArticle(canceled) error = %v, want context.Canceled", err)
		}

		if err := packer.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}

		if len(spool.files) != 0 {
			t.Fatalf("leftover spool files after cancel: %d", len(spool.files))
		}
	})
}

func TestPackerEnforcesPerJobSpoolQuota(t *testing.T) {
	t.Parallel()

	builder := newTestBuilder(testConfig{
		MaxEPUBBytes:     128 * 1024,
		MaxJobSpoolBytes: 150 * 1024,
	})
	spool := builder.spool.(*memSpool)
	packer, err := builder.NewPacker(context.Background(), "2026-03-15", domain.KindleLanguageChinese)
	if err != nil {
		t.Fatalf("NewPacker() error = %v", err)
	}

	var quotaErr error
	for i := range 4 {
		err := packer.AddArticle(context.Background(), domain.KindleArticle{
			ID:       fmt.Sprintf("a-%d", i+1),
			Title:    fmt.Sprintf("文章 %d", i+1),
			HTMLBody: "<p>" + randomText(t, 80*1024) + "</p>",
		})
		if err != nil {
			quotaErr = err
			break
		}
	}

	if quotaErr == nil || !strings.Contains(quotaErr.Error(), "spool quota exceeded") {
		t.Fatalf("expected spool quota error, got %v", quotaErr)
	}

	if err := packer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if len(spool.files) != 0 {
		t.Fatalf("leftover spool files after quota failure: %d", len(spool.files))
	}
}

func TestPackerRetriesSpoolRemovalOnCloseAfterReadBookFailure(t *testing.T) {
	t.Parallel()

	builder := newTestBuilder(testConfig{})
	spool := builder.spool.(*memSpool)
	p, err := builder.NewPacker(context.Background(), "2026-03-15", domain.KindleLanguageChinese)
	if err != nil {
		t.Fatalf("NewPacker() error = %v", err)
	}

	defer func() {
		spool.removeErr = nil
		_ = p.Close()
	}()

	if err := p.AddArticle(context.Background(), domain.KindleArticle{
		ID:       "a-1",
		Title:    "文章 1",
		HTMLBody: "<p>hello</p>",
	}); err != nil {
		t.Fatalf("AddArticle() error = %v", err)
	}

	if _, err := p.Finish(context.Background()); err != nil {
		t.Fatalf("Finish() error = %v", err)
	}

	removeErr := errors.New("transient remove failure")
	spool.removeErr = removeErr

	if _, err := p.ReadBook(context.Background(), 0); !errors.Is(err, removeErr) {
		t.Fatalf("ReadBook() error = %v, want %v", err, removeErr)
	}

	if _, err := p.ReadBook(context.Background(), 0); err == nil || !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("expected consumed error on second ReadBook(), got %v", err)
	}

	if len(spool.files) != 1 {
		t.Fatalf("spool files after failed ReadBook remove = %d, want 1 retained for Close retry", len(spool.files))
	}

	spool.removeErr = nil
	if err := p.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if len(spool.opened) != 1 || !slices.Equal(spool.opened, spool.removed) || len(spool.files) != 0 {
		t.Fatalf("Close retry: opened %v, removed %v, %d files left", spool.opened, spool.removed, len(spool.files))
	}
}
