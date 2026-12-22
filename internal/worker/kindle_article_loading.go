package worker

import (
	"context"
	"log/slog"

	"github.com/eternasuno/lantern/internal/domain"
)

// readLaterSections names the saved-page TOC section in each book language.
var readLaterSections = map[domain.KindleLanguage]string{
	domain.KindleLanguageChinese:  "稍后阅读",
	domain.KindleLanguageEnglish:  "Read Later",
	domain.KindleLanguageJapanese: "後で読む",
}

func (s *KindleSender) loadArticle(ctx context.Context, ref domain.KindleArticleRef, language domain.KindleLanguage) (domain.KindleArticle, bool, error) {
	page, feed, item, err := s.kindleSends.GetKindleArticle(ctx, ref)
	if err != nil {
		return domain.KindleArticle{}, false, err
	}

	if ref.IsSavedPage {
		article, ok := savedPageArticle(page, readLaterSections[language])

		return article, ok, nil
	}

	article, ok := s.feedItemArticle(ctx, feed, item, ref)

	return article, ok, nil
}

func savedPageArticle(page *domain.SavedPage, section string) (domain.KindleArticle, bool) {
	if page == nil {
		return domain.KindleArticle{}, false
	}

	return domain.KindleArticle{
		ID:          page.ID,
		IsSavedPage: true,
		SourceTitle: page.URL.Host(),
		Section:     section,
		URL:         page.URL.RedactedString(),
		Title:       page.Title,
		HTMLBody:    page.Content,
		PublishedAt: page.PublishedAt,
	}, true
}

func (s *KindleSender) feedItemArticle(
	ctx context.Context,
	feed *domain.Feed,
	item *domain.FeedItem,
	ref domain.KindleArticleRef,
) (domain.KindleArticle, bool) {
	if feed == nil || item == nil {
		return domain.KindleArticle{}, false
	}

	sectionID, section := feed.ID, feed.Title
	if ref.FolderID != nil {
		sectionID, section = *ref.FolderID, *ref.FolderName
	}

	body, currentURL := s.feedItemBody(ctx, feed.ReaderMode, *item)
	var articleURL string
	if currentURL != nil {
		articleURL = currentURL.RedactedString()
	}

	return domain.KindleArticle{
		ID:          item.ID,
		IsSavedPage: false,
		SourceTitle: feed.Title,
		SectionID:   sectionID,
		Section:     section,
		URL:         articleURL,
		Title:       item.Title,
		HTMLBody:    body,
		PublishedAt: item.PublishedAt,
	}, true
}

// feedItemBody resolves the article HTML per KD-TEXT-1: the extracted mode prefers
// cached or freshly extracted content, then falls back to the default content.
func (s *KindleSender) feedItemBody(ctx context.Context, readerMode domain.ReaderMode, item domain.FeedItem) (string, *domain.NormalizedURL) {
	if readerMode != domain.ReaderModeExtracted || item.URL == nil {
		return defaultFeedItemBody(item), item.URL
	}

	if item.ExtractedContent != nil {
		if *item.ExtractedContent == "" {
			return defaultFeedItemBody(item), item.URL
		}

		return *item.ExtractedContent, item.URL
	}

	body, currentURL := s.extractFeedItem(ctx, item)
	if body == "" {
		body = defaultFeedItemBody(item)
	}

	return body, currentURL
}

func defaultFeedItemBody(item domain.FeedItem) string {
	if item.Content != nil {
		return *item.Content
	}

	if item.Description != nil {
		return *item.Description
	}

	return ""
}

func (s *KindleSender) extractFeedItem(ctx context.Context, item domain.FeedItem) (string, *domain.NormalizedURL) {
	extracted, err := s.webpageExtractor.ExtractWebpage(ctx, *item.URL)
	if err != nil {
		return "", item.URL
	}

	stored, err := s.feedItems.SaveExtractedContentIfEmpty(ctx, item.ID, *item.URL, extracted.Content)
	if err != nil {
		logFailure(slog.LevelError, "save kindle extracted content failed", err, "item_id", item.ID)

		return extracted.Content, item.URL
	}

	urlUnchanged := stored.URL != nil && stored.URL.Raw() == item.URL.Raw()
	if !urlUnchanged || stored.ExtractedContent == nil {
		return "", stored.URL
	}

	return *stored.ExtractedContent, stored.URL
}
