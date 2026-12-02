package httpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/eternasuno/lantern/internal/domain"
)

var errExtractionsStillRunning = errors.New("extractions still running after cancellation grace")

func (s *Server) WaitExtractions(ctx context.Context) error {
	drained := s.extracts.closeAndDrained()
	s.extracts.cancelInflight()

	select {
	case <-drained:
		return nil
	default:
	}

	select {
	case <-drained:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", errExtractionsStillRunning, ctx.Err())
	}
}

type slotSemaphore chan struct{}

func newSlotSemaphore(capacity int) slotSemaphore {
	return make(slotSemaphore, capacity)
}

func (s slotSemaphore) tryAcquire() bool {
	select {
	case s <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s slotSemaphore) release() {
	<-s
}

func (s *server) withForegroundFetchTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, s.cfg.ForegroundFetchTimeout)
}

func (s *server) extractWebpage(ctx context.Context, pageURL domain.NormalizedURL) (domain.ExtractedArticle, error) {
	if !s.fetchSem.tryAcquire() {
		return domain.ExtractedArticle{}, domain.NewError(domain.ErrTooManyRequests, nil)
	}

	defer s.fetchSem.release()

	fetchCtx, cancel := s.withForegroundFetchTimeout(ctx)
	defer cancel()

	return s.cfg.WebpageExtractor.ExtractWebpage(fetchCtx, pageURL)
}
