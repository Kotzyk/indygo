package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kotzyk/indygo/storage"
)

// CharacterDataStore stores character skills and assets in Postgres.
type CharacterDataStore struct {
	pool *pgxpool.Pool
}

func NewCharacterDataStore(pool *pgxpool.Pool) (*CharacterDataStore, error) {
	if pool == nil {
		return nil, errors.New("postgres pool is required")
	}
	return &CharacterDataStore{pool: pool}, nil
}

func (s *CharacterDataStore) EnsureSchema(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS character_skills (
	character_id BIGINT NOT NULL,
	skill_id BIGINT NOT NULL,
	active_skill_level INTEGER NOT NULL,
	trained_skill_level INTEGER NOT NULL,
	skillpoints_in_skill BIGINT NOT NULL,
	synced_at TIMESTAMPTZ NOT NULL,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	PRIMARY KEY (character_id, skill_id)
);

CREATE INDEX IF NOT EXISTS idx_character_skills_character_id ON character_skills (character_id);

CREATE TABLE IF NOT EXISTS character_assets (
	character_id BIGINT NOT NULL,
	item_id BIGINT NOT NULL,
	type_id BIGINT NOT NULL,
	location_id BIGINT NOT NULL,
	location_type TEXT NOT NULL,
	location_flag TEXT NOT NULL,
	quantity BIGINT NOT NULL,
	is_singleton BOOLEAN NOT NULL,
	is_blueprint_copy BOOLEAN NOT NULL,
	synced_at TIMESTAMPTZ NOT NULL,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	PRIMARY KEY (character_id, item_id)
);

CREATE INDEX IF NOT EXISTS idx_character_assets_character_id ON character_assets (character_id);

CREATE TABLE IF NOT EXISTS character_asset_location_selections (
	character_id BIGINT NOT NULL,
	location_id BIGINT NOT NULL,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	PRIMARY KEY (character_id, location_id)
);

CREATE INDEX IF NOT EXISTS idx_character_asset_location_selections_character_id
	ON character_asset_location_selections (character_id);
`

	if _, err := s.pool.Exec(ctx, schema); err != nil {
		return fmt.Errorf("ensure character data schema: %w", err)
	}
	return nil
}

func (s *CharacterDataStore) ReplaceCharacterSkills(ctx context.Context, snapshot storage.CharacterSkillsSnapshot) error {
	normalized, err := normalizeSkillsSnapshot(snapshot)
	if err != nil {
		return err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin replace character skills tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `DELETE FROM character_skills WHERE character_id = $1`, normalized.CharacterID); err != nil {
		return fmt.Errorf("delete existing character skills: %w", err)
	}

	if len(normalized.Skills) > 0 {
		batch := &pgx.Batch{}
		for _, skill := range normalized.Skills {
			batch.Queue(
				`INSERT INTO character_skills (
					character_id,
					skill_id,
					active_skill_level,
					trained_skill_level,
					skillpoints_in_skill,
					synced_at,
					updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, NOW())`,
				skill.CharacterID,
				skill.SkillID,
				skill.ActiveSkillLevel,
				skill.TrainedSkillLevel,
				skill.SkillPointsInSkill,
				skill.SyncedAt.UTC(),
			)
		}

		results := tx.SendBatch(ctx, batch)
		if err := results.Close(); err != nil {
			return fmt.Errorf("insert character skills batch: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit replace character skills tx: %w", err)
	}
	return nil
}

func (s *CharacterDataStore) ListCharacterSkills(ctx context.Context, characterID int64) ([]storage.CharacterSkill, error) {
	if characterID <= 0 {
		return nil, errors.New("character id must be > 0")
	}

	rows, err := s.pool.Query(ctx, `
SELECT
	character_id,
	skill_id,
	active_skill_level,
	trained_skill_level,
	skillpoints_in_skill,
	synced_at,
	updated_at
FROM character_skills
WHERE character_id = $1
ORDER BY skill_id ASC`, characterID)
	if err != nil {
		return nil, fmt.Errorf("query character skills: %w", err)
	}
	defer rows.Close()

	out := make([]storage.CharacterSkill, 0)
	for rows.Next() {
		var skill storage.CharacterSkill
		if err := rows.Scan(
			&skill.CharacterID,
			&skill.SkillID,
			&skill.ActiveSkillLevel,
			&skill.TrainedSkillLevel,
			&skill.SkillPointsInSkill,
			&skill.SyncedAt,
			&skill.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan character skill row: %w", err)
		}
		out = append(out, skill)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate character skills rows: %w", err)
	}

	return out, nil
}

func (s *CharacterDataStore) ReplaceCharacterAssets(ctx context.Context, snapshot storage.CharacterAssetsSnapshot) error {
	normalized, err := normalizeAssetsSnapshot(snapshot)
	if err != nil {
		return err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin replace character assets tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `DELETE FROM character_assets WHERE character_id = $1`, normalized.CharacterID); err != nil {
		return fmt.Errorf("delete existing character assets: %w", err)
	}

	if len(normalized.Assets) > 0 {
		batch := &pgx.Batch{}
		for _, asset := range normalized.Assets {
			batch.Queue(
				`INSERT INTO character_assets (
					character_id,
					item_id,
					type_id,
					location_id,
					location_type,
					location_flag,
					quantity,
					is_singleton,
					is_blueprint_copy,
					synced_at,
					updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW())`,
				asset.CharacterID,
				asset.ItemID,
				asset.TypeID,
				asset.LocationID,
				asset.LocationType,
				asset.LocationFlag,
				asset.Quantity,
				asset.IsSingleton,
				asset.IsBlueprintCopy,
				asset.SyncedAt.UTC(),
			)
		}

		results := tx.SendBatch(ctx, batch)
		if err := results.Close(); err != nil {
			return fmt.Errorf("insert character assets batch: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit replace character assets tx: %w", err)
	}
	return nil
}

func (s *CharacterDataStore) ListCharacterAssets(ctx context.Context, characterID int64) ([]storage.CharacterAsset, error) {
	if characterID <= 0 {
		return nil, errors.New("character id must be > 0")
	}

	return s.listCharacterAssetsByQuery(ctx, `
SELECT
	character_id,
	item_id,
	type_id,
	location_id,
	location_type,
	location_flag,
	quantity,
	is_singleton,
	is_blueprint_copy,
	synced_at,
	updated_at
FROM character_assets
WHERE character_id = $1
ORDER BY item_id ASC`, characterID)
}

func (s *CharacterDataStore) ListCharacterAssetsAtLocation(ctx context.Context, characterID, locationID int64) ([]storage.CharacterAsset, error) {
	if characterID <= 0 {
		return nil, errors.New("character id must be > 0")
	}
	if locationID <= 0 {
		return nil, errors.New("location id must be > 0")
	}

	return s.listCharacterAssetsByQuery(ctx, `
SELECT
	character_id,
	item_id,
	type_id,
	location_id,
	location_type,
	location_flag,
	quantity,
	is_singleton,
	is_blueprint_copy,
	synced_at,
	updated_at
FROM character_assets
WHERE character_id = $1
	AND location_id = $2
ORDER BY item_id ASC`, characterID, locationID)
}

func (s *CharacterDataStore) ListCharacterAssetLocations(ctx context.Context, characterID int64) ([]storage.CharacterAssetLocation, error) {
	if characterID <= 0 {
		return nil, errors.New("character id must be > 0")
	}

	rows, err := s.pool.Query(ctx, `
WITH selection_state AS (
	SELECT EXISTS (
		SELECT 1
		FROM character_asset_location_selections
		WHERE character_id = $1
	) AS has_selection
)
SELECT
	a.character_id,
	a.location_id,
	a.location_type,
	COUNT(*)::BIGINT AS asset_count,
	COALESCE(SUM(a.quantity), 0)::BIGINT AS total_quantity,
	MAX(a.synced_at) AS synced_at,
	CASE
		WHEN ss.has_selection THEN (sel.location_id IS NOT NULL)
		ELSE TRUE
	END AS is_counted
FROM character_assets a
CROSS JOIN selection_state ss
LEFT JOIN character_asset_location_selections sel
	ON sel.character_id = a.character_id
	AND sel.location_id = a.location_id
WHERE a.character_id = $1
GROUP BY
	a.character_id,
	a.location_id,
	a.location_type,
	ss.has_selection,
	sel.location_id
ORDER BY a.location_type ASC, a.location_id ASC`, characterID)
	if err != nil {
		return nil, fmt.Errorf("query character asset locations: %w", err)
	}
	defer rows.Close()

	out := make([]storage.CharacterAssetLocation, 0)
	for rows.Next() {
		var location storage.CharacterAssetLocation
		if err := rows.Scan(
			&location.CharacterID,
			&location.LocationID,
			&location.LocationType,
			&location.AssetCount,
			&location.TotalQuantity,
			&location.SyncedAt,
			&location.IsCounted,
		); err != nil {
			return nil, fmt.Errorf("scan character asset location row: %w", err)
		}
		out = append(out, location)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate character asset locations rows: %w", err)
	}

	return out, nil
}

func (s *CharacterDataStore) ReplaceCountedAssetLocations(ctx context.Context, characterID int64, locationIDs []int64) error {
	if characterID <= 0 {
		return errors.New("character id must be > 0")
	}

	normalized, err := normalizeLocationIDs(locationIDs)
	if err != nil {
		return err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin replace counted locations tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, `DELETE FROM character_asset_location_selections WHERE character_id = $1`, characterID); err != nil {
		return fmt.Errorf("delete counted asset locations: %w", err)
	}

	if len(normalized) > 0 {
		batch := &pgx.Batch{}
		for _, locationID := range normalized {
			batch.Queue(
				`INSERT INTO character_asset_location_selections (
					character_id,
					location_id,
					updated_at
				) VALUES ($1, $2, NOW())`,
				characterID,
				locationID,
			)
		}
		results := tx.SendBatch(ctx, batch)
		if err := results.Close(); err != nil {
			return fmt.Errorf("insert counted asset locations batch: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit replace counted locations tx: %w", err)
	}
	return nil
}

func (s *CharacterDataStore) ListCharacterAssetsInCountedLocations(ctx context.Context, characterID int64) ([]storage.CharacterAsset, error) {
	if characterID <= 0 {
		return nil, errors.New("character id must be > 0")
	}

	var hasSelection bool
	if err := s.pool.QueryRow(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM character_asset_location_selections WHERE character_id = $1)`,
		characterID,
	).Scan(&hasSelection); err != nil {
		return nil, fmt.Errorf("check counted asset location selection existence: %w", err)
	}
	if !hasSelection {
		return s.ListCharacterAssets(ctx, characterID)
	}

	return s.listCharacterAssetsByQuery(ctx, `
SELECT
	a.character_id,
	a.item_id,
	a.type_id,
	a.location_id,
	a.location_type,
	a.location_flag,
	a.quantity,
	a.is_singleton,
	a.is_blueprint_copy,
	a.synced_at,
	a.updated_at
FROM character_assets a
JOIN character_asset_location_selections s
	ON s.character_id = a.character_id
	AND s.location_id = a.location_id
WHERE a.character_id = $1
ORDER BY a.item_id ASC`, characterID)
}

func (s *CharacterDataStore) listCharacterAssetsByQuery(ctx context.Context, query string, args ...any) ([]storage.CharacterAsset, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query character assets: %w", err)
	}
	defer rows.Close()

	out := make([]storage.CharacterAsset, 0)
	for rows.Next() {
		var asset storage.CharacterAsset
		if err := rows.Scan(
			&asset.CharacterID,
			&asset.ItemID,
			&asset.TypeID,
			&asset.LocationID,
			&asset.LocationType,
			&asset.LocationFlag,
			&asset.Quantity,
			&asset.IsSingleton,
			&asset.IsBlueprintCopy,
			&asset.SyncedAt,
			&asset.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan character asset row: %w", err)
		}
		out = append(out, asset)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate character assets rows: %w", err)
	}

	return out, nil
}

func normalizeSkillsSnapshot(snapshot storage.CharacterSkillsSnapshot) (storage.CharacterSkillsSnapshot, error) {
	if snapshot.CharacterID <= 0 {
		return storage.CharacterSkillsSnapshot{}, errors.New("character id must be > 0")
	}
	syncedAt := snapshot.SyncedAt
	if syncedAt.IsZero() {
		syncedAt = time.Now().UTC()
	} else {
		syncedAt = syncedAt.UTC()
	}

	bySkillID := make(map[int64]storage.CharacterSkill, len(snapshot.Skills))
	for _, skill := range snapshot.Skills {
		if skill.CharacterID == 0 {
			skill.CharacterID = snapshot.CharacterID
		}
		if skill.CharacterID != snapshot.CharacterID {
			return storage.CharacterSkillsSnapshot{}, fmt.Errorf("skill character id %d does not match snapshot character id %d", skill.CharacterID, snapshot.CharacterID)
		}
		if skill.SkillID <= 0 {
			return storage.CharacterSkillsSnapshot{}, errors.New("skill id must be > 0")
		}
		if skill.ActiveSkillLevel < 0 {
			return storage.CharacterSkillsSnapshot{}, errors.New("active skill level must be >= 0")
		}
		if skill.TrainedSkillLevel < 0 {
			return storage.CharacterSkillsSnapshot{}, errors.New("trained skill level must be >= 0")
		}
		if skill.SkillPointsInSkill < 0 {
			return storage.CharacterSkillsSnapshot{}, errors.New("skill points in skill must be >= 0")
		}
		skill.SyncedAt = syncedAt
		bySkillID[skill.SkillID] = skill
	}

	skillIDs := make([]int64, 0, len(bySkillID))
	for skillID := range bySkillID {
		skillIDs = append(skillIDs, skillID)
	}
	sort.Slice(skillIDs, func(i, j int) bool { return skillIDs[i] < skillIDs[j] })

	out := storage.CharacterSkillsSnapshot{
		CharacterID: snapshot.CharacterID,
		SyncedAt:    syncedAt,
		Skills:      make([]storage.CharacterSkill, 0, len(skillIDs)),
	}
	for _, skillID := range skillIDs {
		out.Skills = append(out.Skills, bySkillID[skillID])
	}

	return out, nil
}

func normalizeAssetsSnapshot(snapshot storage.CharacterAssetsSnapshot) (storage.CharacterAssetsSnapshot, error) {
	if snapshot.CharacterID <= 0 {
		return storage.CharacterAssetsSnapshot{}, errors.New("character id must be > 0")
	}
	syncedAt := snapshot.SyncedAt
	if syncedAt.IsZero() {
		syncedAt = time.Now().UTC()
	} else {
		syncedAt = syncedAt.UTC()
	}

	byItemID := make(map[int64]storage.CharacterAsset, len(snapshot.Assets))
	for _, asset := range snapshot.Assets {
		if asset.CharacterID == 0 {
			asset.CharacterID = snapshot.CharacterID
		}
		if asset.CharacterID != snapshot.CharacterID {
			return storage.CharacterAssetsSnapshot{}, fmt.Errorf("asset character id %d does not match snapshot character id %d", asset.CharacterID, snapshot.CharacterID)
		}
		if asset.ItemID <= 0 {
			return storage.CharacterAssetsSnapshot{}, errors.New("item id must be > 0")
		}
		if asset.TypeID <= 0 {
			return storage.CharacterAssetsSnapshot{}, errors.New("type id must be > 0")
		}
		asset.LocationType = strings.TrimSpace(asset.LocationType)
		if asset.LocationType == "" {
			return storage.CharacterAssetsSnapshot{}, errors.New("location type is required")
		}
		asset.LocationFlag = strings.TrimSpace(asset.LocationFlag)
		if asset.LocationFlag == "" {
			return storage.CharacterAssetsSnapshot{}, errors.New("location flag is required")
		}
		asset.SyncedAt = syncedAt
		byItemID[asset.ItemID] = asset
	}

	itemIDs := make([]int64, 0, len(byItemID))
	for itemID := range byItemID {
		itemIDs = append(itemIDs, itemID)
	}
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })

	out := storage.CharacterAssetsSnapshot{
		CharacterID: snapshot.CharacterID,
		SyncedAt:    syncedAt,
		Assets:      make([]storage.CharacterAsset, 0, len(itemIDs)),
	}
	for _, itemID := range itemIDs {
		out.Assets = append(out.Assets, byItemID[itemID])
	}

	return out, nil
}

func normalizeLocationIDs(locationIDs []int64) ([]int64, error) {
	seen := make(map[int64]struct{}, len(locationIDs))
	out := make([]int64, 0, len(locationIDs))
	for _, locationID := range locationIDs {
		if locationID <= 0 {
			return nil, errors.New("location id must be > 0")
		}
		if _, ok := seen[locationID]; ok {
			continue
		}
		seen[locationID] = struct{}{}
		out = append(out, locationID)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}
