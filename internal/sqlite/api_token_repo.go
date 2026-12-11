package sqlite

import (
	"context"
	"database/sql"

	"github.com/eternasuno/lantern/internal/domain"
)

type APITokenRepo struct {
	read  *sql.DB
	write *sql.DB
}

var _ domain.APITokenRepository = (*APITokenRepo)(nil)

func (r *APITokenRepo) List(ctx context.Context) ([]domain.APIToken, error) {
	rows, err := r.read.QueryContext(ctx, `SELECT id, name, created_at FROM api_token ORDER BY id ASC`)
	if err != nil {
		return nil, domain.NewError(domain.ErrAPITokenRepositoryError, err)
	}

	defer closeRows(rows)

	tokens := []domain.APIToken{}
	for rows.Next() {
		var token domain.APIToken
		var createdAt int64
		if err := rows.Scan(&token.ID, &token.Name, &createdAt); err != nil {
			return nil, domain.NewError(domain.ErrAPITokenRepositoryError, err)
		}

		token.CreatedAt = millisToTime(createdAt)
		tokens = append(tokens, token)
	}

	if err := rows.Err(); err != nil {
		return nil, domain.NewError(domain.ErrAPITokenRepositoryError, err)
	}

	return tokens, nil
}

func (r *APITokenRepo) Create(ctx context.Context, token domain.APIToken, hash []byte) (domain.APIToken, error) {
	createdAt := timeToMillis(token.CreatedAt)
	err := withTx(ctx, r.write, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_token`).Scan(&count); err != nil {
			return err
		}

		if count >= domain.MaxAPITokens {
			return domain.NewError(domain.ErrAPITokenLimitExceeded, nil)
		}

		_, err := tx.ExecContext(ctx, `INSERT INTO api_token (id, name, token_hash, created_at) VALUES (?, ?, ?, ?)`,
			token.ID, token.Name, hash, createdAt)

		return err
	})
	if err != nil {
		return domain.APIToken{}, wrapRepositoryError(err, domain.ErrAPITokenRepositoryError)
	}

	token.CreatedAt = millisToTime(createdAt)

	return token, nil
}

func (r *APITokenRepo) Delete(ctx context.Context, id string) error {
	if _, err := r.write.ExecContext(ctx, `DELETE FROM api_token WHERE id = ?`, id); err != nil {
		return domain.NewError(domain.ErrAPITokenRepositoryError, err)
	}

	return nil
}

func (r *APITokenRepo) ExistsByHash(ctx context.Context, hash []byte) (bool, error) {
	var exists bool
	if err := r.read.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM api_token WHERE token_hash = ?)`, hash).Scan(&exists); err != nil {
		return false, domain.NewError(domain.ErrAPITokenRepositoryError, err)
	}

	return exists, nil
}
