package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/eternasuno/lantern/internal/domain"
)

type FolderRepo struct {
	read  *sql.DB
	write *sql.DB
}

func (r *FolderRepo) List(ctx context.Context) ([]domain.Folder, error) {
	folders, err := queryFolders(ctx, r.read)
	if err != nil {
		return nil, domain.NewError(domain.ErrFolderRepositoryError, err)
	}

	return folders, nil
}

func queryFolders(ctx context.Context, querier rowsQuerier) ([]domain.Folder, error) {
	rows, err := querier.QueryContext(ctx, `SELECT id, name FROM folder ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, err
	}

	defer closeRows(rows)

	folders := []domain.Folder{}
	for rows.Next() {
		var folder domain.Folder
		if err := rows.Scan(&folder.ID, &folder.Name); err != nil {
			return nil, err
		}

		folders = append(folders, folder)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return folders, nil
}

func (r *FolderRepo) Create(ctx context.Context, id string, name string) (domain.Folder, error) {
	folder := domain.Folder{}
	err := r.write.
		QueryRowContext(ctx, `INSERT INTO folder (id, name) VALUES (?, ?) ON CONFLICT (name) DO NOTHING RETURNING id, name`, id, name).
		Scan(&folder.ID, &folder.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Folder{}, domain.NewError(domain.ErrFolderAlreadyExists, nil)
	}

	if err != nil {
		return domain.Folder{}, domain.NewError(domain.ErrFolderRepositoryError, err)
	}

	return folder, nil
}

func (r *FolderRepo) Rename(ctx context.Context, id string, name string) error {
	var updatedID string
	err := r.write.QueryRowContext(
		ctx,
		`UPDATE folder SET name = ? WHERE id = ? RETURNING id`,
		name,
		id,
	).Scan(&updatedID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.NewError(domain.ErrFolderNotFound, nil)
	}

	if err != nil {
		if isUniqueViolation(err, "folder.name") {
			return domain.NewError(domain.ErrFolderAlreadyExists, nil)
		}

		return domain.NewError(domain.ErrFolderRepositoryError, err)
	}

	return nil
}

func (r *FolderRepo) Delete(ctx context.Context, id string) error {
	if _, err := r.write.ExecContext(ctx, `DELETE FROM folder WHERE id = ?`, id); err != nil {
		return domain.NewError(domain.ErrFolderRepositoryError, err)
	}

	return nil
}
