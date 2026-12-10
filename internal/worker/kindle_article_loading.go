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

	article, ok := s.feedItemArticle(ctx, feed, item, ref.FolderName)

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
	folderName *string,
) (domain.KindleArticle, bool) {
	if feed == nil || item == nil {
		return domain.KindleArticle{}, false
	}

	section := feed.Title
	if folderName != nil {
		section = *folderName
	}

	return domain.KindleArticle{
		ID:          item.ID,
		IsSavedPage: false,
		SourceTitle: feed.Title,
		Section:     section,
		URL:         item.URL.RedactedString(),
		Title:       item.Title,
		HTMLBody:    s.feedItemBody(ctx, *feed, *item),
		PublishedAt: item.PublishedAt,
	}, true
}

// feedItemBody resolves the article HTML per KD-TEXT-1: the extracted mode prefers
// cached or freshly extracted content, then fall back to the default content.
func (s *KindleSender) feedItemBody(ctx context.Context, feed domain.Feed, item domain.FeedItem) string {
	if feed.ReaderMode == domain.ReaderModeExtracted {
		if extracted := s.extractedFeedItemBody(ctx, item); extracted != "" {
			return extracted
		}
	}

	return defaultFeedItemBody(item)
}

func (s *KindleSender) extractedFeedItemBody(ctx context.Context, item domain.FeedItem) string {
	if item.ExtractedContent != nil {
		return *item.ExtractedContent
	}

	return s.extractFeedItem(ctx, item)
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

func (s *KindleSender) extractFeedItem(ctx context.Context, item domain.FeedItem) string {
	extracted, err := s.webpageExtractor.ExtractWebpage(ctx, item.URL)
	if err != nil {
		return ""
	}

	stored, err := s.feedItems.SaveExtractedContentIfEmpty(ctx, item.ID, item.URL, extracted.Content)
	if err != nil {
		logFailure(slog.LevelError, "save kindle extracted content failed", err, "item_id", item.ID)

		return extracted.Content
	}

	if stored == nil {
		return ""
	}

	urlChanged := stored.URL.Raw() != item.URL.Raw()
	if urlChanged || stored.ExtractedContent == nil {
		return ""
	}

	return *stored.ExtractedContent
}
