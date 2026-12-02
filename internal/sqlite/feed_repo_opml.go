package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

type opmlImporter struct {
	ctx       context.Context
	tx        *sql.Tx
	now       time.Time
	folderIDs map[string]string
	result    domain.OPMLImportResult
}

func (r *FeedRepo) ExportOPML(ctx context.Context) ([]domain.OPMLExportFolder, []domain.Feed, error) {
	tx, err := r.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	defer func() { _ = tx.Rollback() }()

	folders, err := queryFolders(ctx, tx)
	if err != nil {
		return nil, nil, domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	feeds, err := queryFeeds(ctx, tx)
	if err != nil {
		return nil, nil, domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, domain.NewError(domain.ErrFeedRepositoryError, err)
	}

	exportFolders, topFeeds := groupOPMLFeeds(folders, feeds)

	return exportFolders, topFeeds, nil
}

func groupOPMLFeeds(folders []domain.Folder, feeds []domain.Feed) ([]domain.OPMLExportFolder, []domain.Feed) {
	grouped := make(map[string][]domain.Feed, len(folders))
	topFeeds := make([]domain.Feed, 0, len(feeds))
	for _, feed := range feeds {
		if feed.FolderID == nil {
			topFeeds = append(topFeeds, feed)
			continue
		}

		grouped[*feed.FolderID] = append(grouped[*feed.FolderID], feed)
	}

	exportFolders := make([]domain.OPMLExportFolder, 0, len(folders))
	for _, folder := range folders {
		exportFolders = append(exportFolders, domain.OPMLExportFolder{Name: folder.Name, Feeds: grouped[folder.ID]})
	}

	return exportFolders, topFeeds
}

// ImportOPML inserts the new feeds, each with a schedule due at now, in one transaction.
func (r *FeedRepo) ImportOPML(ctx context.Context, doc domain.OPMLDocument, now time.Time) (domain.OPMLImportResult, error) {
	importer := &opmlImporter{ctx: ctx, now: now, result: domain.OPMLImportResult{SkippedFeeds: doc.SkippedInvalid}}
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		if err := importer.run(tx, doc); err != nil {
			return err
		}

		return checkCurrentFeedItemBudget(ctx, tx)
	})
	if err != nil {
		return domain.OPMLImportResult{}, wrapRepositoryError(err, domain.ErrFeedRepositoryError)
	}

	return importer.result, nil
}

func (i *opmlImporter) run(tx *sql.Tx, doc domain.OPMLDocument) error {
	folderIDs, err := loadFolderIDs(i.ctx, tx, doc.Folders)
	if err != nil {
		return err
	}

	i.tx = tx
	i.folderIDs = folderIDs

	for _, name := range doc.Folders {
		if _, err := i.ensureFolder(name); err != nil {
			return err
		}
	}

	for _, input := range doc.Feeds {
		if err := i.importFeed(input); err != nil {
			return err
		}
	}

	return nil
}

func loadFolderIDs(ctx context.Context, tx *sql.Tx, names []string) (map[string]string, error) {
	if len(names) == 0 {
		return map[string]string{}, nil
	}

	payload, err := encodeIDs(names)
	if err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, loadFolderIDsByNameQuery, payload)
	if err != nil {
		return nil, err
	}

	defer closeRows(rows)

	folderIDs := make(map[string]string, len(names))
	for rows.Next() {
		var id string
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}

		folderIDs[name] = id
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return folderIDs, nil
}

func (i *opmlImporter) ensureFolder(name string) (string, error) {
	if id, ok := i.folderIDs[name]; ok {
		return id, nil
	}

	id := domain.NewID()
	if _, err := i.tx.ExecContext(i.ctx, `INSERT INTO folder (id, name) VALUES (?, ?)`, id, name); err != nil {
		return "", err
	}

	i.folderIDs[name] = id
	i.result.CreatedFolders++

	return id, nil
}

func (i *opmlImporter) resolveFeedFolder(folderName *string) (*string, error) {
	if folderName == nil {
		return nil, nil
	}

	id, err := i.ensureFolder(*folderName)
	if err != nil {
		return nil, err
	}

	return &id, nil
}

func (i *opmlImporter) importFeed(input domain.OPMLFeedInput) error {
	folderID, err := i.resolveFeedFolder(input.FolderName)
	if err != nil {
		return err
	}

	id := domain.NewID()
	result, err := i.tx.ExecContext(
		i.ctx,
		`INSERT INTO feed (id, url, title, folder_id, reader_mode, sort_order) VALUES (?, ?, ?, ?, 'default', 'newest') ON CONFLICT (url) DO NOTHING`,
		id,
		input.URL.Raw(),
		input.Title,
		optionalString(folderID),
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected == 0 {
		i.result.SkippedFeeds++

		return nil
	}

	i.result.ImportedFeeds++

	return insertFeedSchedule(i.ctx, i.tx, id, i.now)
}
