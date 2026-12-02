package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type sharedAccessRepository struct {
	db *sql.DB
}

func NewSharedAccessRepository(db *sql.DB) service.SharedAccessRepository {
	return &sharedAccessRepository{db: db}
}

func (r *sharedAccessRepository) Replace(ctx context.Context, userID int64, keyIDs, groupIDs []int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Serialize replacements, including when the recipient has no existing grants.
	var id int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE", userID).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrUserNotFound
		}
		return err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM user_shared_api_keys WHERE user_id = $1", userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM user_shared_account_groups WHERE user_id = $1", userID); err != nil {
		return err
	}
	keys, err := tx.ExecContext(ctx, `
		INSERT INTO user_shared_api_keys (user_id, api_key_id)
		SELECT $1, k.id FROM api_keys k JOIN users u ON u.id = k.user_id
		WHERE k.id = ANY($2) AND k.deleted_at IS NULL AND u.deleted_at IS NULL
	`, userID, pq.Array(keyIDs))
	if err != nil {
		return err
	}
	groups, err := tx.ExecContext(ctx, `
		INSERT INTO user_shared_account_groups (user_id, group_id)
		SELECT $1, id FROM groups WHERE id = ANY($2) AND deleted_at IS NULL
	`, userID, pq.Array(groupIDs))
	if err != nil {
		return err
	}
	keyCount, err := keys.RowsAffected()
	if err != nil {
		return err
	}
	groupCount, err := groups.RowsAffected()
	if err != nil {
		return err
	}
	if keyCount != int64(len(keyIDs)) || groupCount != int64(len(groupIDs)) {
		return service.ErrInvalidSharedResources
	}
	return tx.Commit()
}

func (r *sharedAccessRepository) ListKeys(ctx context.Context, userID int64, includeOwner bool) ([]service.SharedKey, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT k.id, k.name, k.status, CASE WHEN $2 THEN u.email ELSE '' END
		FROM user_shared_api_keys s
		JOIN api_keys k ON k.id = s.api_key_id AND k.deleted_at IS NULL
		JOIN users u ON u.id = k.user_id AND u.deleted_at IS NULL
		WHERE s.user_id = $1 ORDER BY k.name, k.id
	`, userID, includeOwner)
	return readSharedKeys(rows, err)
}

func (r *sharedAccessRepository) ListKeyChoices(ctx context.Context, search string, params pagination.PaginationParams) ([]service.SharedKey, int64, error) {
	const filter = `
		FROM api_keys k JOIN users u ON u.id = k.user_id
		WHERE k.deleted_at IS NULL AND u.deleted_at IS NULL AND
			($1 = '' OR strpos(lower(k.name), lower($1)) > 0 OR
			strpos(lower(u.email), lower($1)) > 0 OR k.id::text = $1)
	`
	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT count(*) "+filter, search).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, "SELECT k.id, k.name, k.status, u.email "+filter+
		" ORDER BY k.id DESC LIMIT $2 OFFSET $3", search, params.Limit(), params.Offset())
	keys, err := readSharedKeys(rows, err)
	return keys, total, err
}

func readSharedKeys(rows *sql.Rows, err error) ([]service.SharedKey, error) {
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	keys := make([]service.SharedKey, 0)
	for rows.Next() {
		var key service.SharedKey
		if err := rows.Scan(&key.ID, &key.Name, &key.Status, &key.OwnerEmail); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (r *sharedAccessRepository) RevealKey(ctx context.Context, userID, keyID int64) (string, error) {
	var key string
	err := r.db.QueryRowContext(ctx, `
		SELECT k.key FROM user_shared_api_keys s
		JOIN api_keys k ON k.id = s.api_key_id AND k.deleted_at IS NULL
		JOIN users u ON u.id = k.user_id AND u.deleted_at IS NULL
		WHERE s.user_id = $1 AND s.api_key_id = $2
	`, userID, keyID).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", service.ErrSharedResourceNotFound
	}
	return key, err
}

func (r *sharedAccessRepository) ListGroups(ctx context.Context, userID int64) ([]service.SharedGroup, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT g.id, g.name, g.platform
		FROM user_shared_account_groups s
		JOIN groups g ON g.id = s.group_id AND g.deleted_at IS NULL
		WHERE s.user_id = $1 ORDER BY g.sort_order, g.id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	groups := make([]service.SharedGroup, 0)
	for rows.Next() {
		var group service.SharedGroup
		if err := rows.Scan(&group.ID, &group.Name, &group.Platform); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func (r *sharedAccessRepository) CheckGroup(ctx context.Context, userID, groupID int64) error {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		SELECT g.id FROM user_shared_account_groups s
		JOIN groups g ON g.id = s.group_id AND g.deleted_at IS NULL
		WHERE s.user_id = $1 AND s.group_id = $2
	`, userID, groupID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrSharedResourceNotFound
	}
	return err
}

func (r *sharedAccessRepository) CheckAccount(ctx context.Context, userID, groupID, accountID int64) error {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		SELECT a.id FROM user_shared_account_groups s
		JOIN groups g ON g.id = s.group_id AND g.deleted_at IS NULL
		JOIN account_groups ag ON ag.group_id = g.id
		JOIN accounts a ON a.id = ag.account_id AND a.deleted_at IS NULL
		WHERE s.user_id = $1 AND s.group_id = $2 AND a.id = $3
	`, userID, groupID, accountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrSharedResourceNotFound
	}
	return err
}
