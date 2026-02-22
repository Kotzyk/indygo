package storage

import (
	"context"
	"time"
)

// CharacterSkill stores one skill row for a character.
type CharacterSkill struct {
	CharacterID        int64
	SkillID            int64
	ActiveSkillLevel   int32
	TrainedSkillLevel  int32
	SkillPointsInSkill int64
	SyncedAt           time.Time
	UpdatedAt          time.Time
}

// CharacterSkillsSnapshot is the full skill set for one character at a sync time.
type CharacterSkillsSnapshot struct {
	CharacterID int64
	SyncedAt    time.Time
	Skills      []CharacterSkill
}

// CharacterAsset stores one asset row for a character.
type CharacterAsset struct {
	CharacterID     int64
	ItemID          int64
	TypeID          int64
	LocationID      int64
	LocationType    string
	LocationFlag    string
	Quantity        int64
	IsSingleton     bool
	IsBlueprintCopy bool
	SyncedAt        time.Time
	UpdatedAt       time.Time
}

// CharacterAssetsSnapshot is the full asset set for one character at a sync time.
type CharacterAssetsSnapshot struct {
	CharacterID int64
	SyncedAt    time.Time
	Assets      []CharacterAsset
}

// CharacterAssetLocation is an aggregate view for asset drilldown per location.
type CharacterAssetLocation struct {
	CharacterID   int64
	LocationID    int64
	LocationType  string
	AssetCount    int64
	TotalQuantity int64
	SyncedAt      time.Time
	IsCounted     bool
}

// CharacterDataStore persists character skills/assets snapshots.
type CharacterDataStore interface {
	ReplaceCharacterSkills(ctx context.Context, snapshot CharacterSkillsSnapshot) error
	ListCharacterSkills(ctx context.Context, characterID int64) ([]CharacterSkill, error)
	ReplaceCharacterAssets(ctx context.Context, snapshot CharacterAssetsSnapshot) error
	ListCharacterAssets(ctx context.Context, characterID int64) ([]CharacterAsset, error)
	ListCharacterAssetsAtLocation(ctx context.Context, characterID, locationID int64) ([]CharacterAsset, error)
	ListCharacterAssetLocations(ctx context.Context, characterID int64) ([]CharacterAssetLocation, error)
	ReplaceCountedAssetLocations(ctx context.Context, characterID int64, locationIDs []int64) error
	ListCharacterAssetsInCountedLocations(ctx context.Context, characterID int64) ([]CharacterAsset, error)
}
