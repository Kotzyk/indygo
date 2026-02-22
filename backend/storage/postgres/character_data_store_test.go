package postgres

import (
	"testing"
	"time"

	"github.com/kotzyk/indygo/storage"
)

func TestNormalizeSkillsSnapshot_DeduplicatesAndNormalizesCharacterID(t *testing.T) {
	syncedAt := time.Date(2026, 2, 22, 18, 0, 0, 0, time.UTC)

	got, err := normalizeSkillsSnapshot(storage.CharacterSkillsSnapshot{
		CharacterID: 90000001,
		SyncedAt:    syncedAt,
		Skills: []storage.CharacterSkill{
			{
				SkillID:            333,
				ActiveSkillLevel:   4,
				TrainedSkillLevel:  4,
				SkillPointsInSkill: 512000,
			},
			{
				CharacterID:        90000001,
				SkillID:            333,
				ActiveSkillLevel:   5,
				TrainedSkillLevel:  5,
				SkillPointsInSkill: 1024000,
			},
			{
				SkillID:            332,
				ActiveSkillLevel:   3,
				TrainedSkillLevel:  4,
				SkillPointsInSkill: 256000,
			},
		},
	})
	if err != nil {
		t.Fatalf("normalizeSkillsSnapshot() error = %v", err)
	}

	if len(got.Skills) != 2 {
		t.Fatalf("len(Skills) = %d, want 2", len(got.Skills))
	}
	if got.Skills[0].SkillID != 332 || got.Skills[1].SkillID != 333 {
		t.Fatalf("skill ordering = [%d, %d], want [332, 333]", got.Skills[0].SkillID, got.Skills[1].SkillID)
	}
	if got.Skills[1].ActiveSkillLevel != 5 {
		t.Fatalf("deduplicated skill active level = %d, want 5", got.Skills[1].ActiveSkillLevel)
	}
	for _, skill := range got.Skills {
		if skill.CharacterID != 90000001 {
			t.Fatalf("CharacterID = %d, want 90000001", skill.CharacterID)
		}
		if !skill.SyncedAt.Equal(syncedAt) {
			t.Fatalf("SyncedAt = %v, want %v", skill.SyncedAt, syncedAt)
		}
	}
}

func TestNormalizeSkillsSnapshot_RejectsInvalidData(t *testing.T) {
	_, err := normalizeSkillsSnapshot(storage.CharacterSkillsSnapshot{
		CharacterID: 90000001,
		Skills: []storage.CharacterSkill{
			{
				SkillID:            0,
				ActiveSkillLevel:   1,
				TrainedSkillLevel:  1,
				SkillPointsInSkill: 1000,
			},
		},
	})
	if err == nil {
		t.Fatal("normalizeSkillsSnapshot() error = nil, want validation error")
	}
}

func TestNormalizeAssetsSnapshot_DeduplicatesAndTrimsText(t *testing.T) {
	syncedAt := time.Date(2026, 2, 22, 18, 5, 0, 0, time.UTC)

	got, err := normalizeAssetsSnapshot(storage.CharacterAssetsSnapshot{
		CharacterID: 90000001,
		SyncedAt:    syncedAt,
		Assets: []storage.CharacterAsset{
			{
				ItemID:          42,
				TypeID:          34,
				LocationID:      60003760,
				LocationType:    " station ",
				LocationFlag:    " Hangar ",
				Quantity:        1000,
				IsSingleton:     false,
				IsBlueprintCopy: false,
			},
			{
				ItemID:          42,
				TypeID:          35,
				LocationID:      60003760,
				LocationType:    "station",
				LocationFlag:    "Hangar",
				Quantity:        2000,
				IsSingleton:     false,
				IsBlueprintCopy: false,
			},
			{
				ItemID:          43,
				TypeID:          1230,
				LocationID:      60003760,
				LocationType:    "station",
				LocationFlag:    "CorpSAG1",
				Quantity:        -2,
				IsSingleton:     true,
				IsBlueprintCopy: true,
			},
		},
	})
	if err != nil {
		t.Fatalf("normalizeAssetsSnapshot() error = %v", err)
	}

	if len(got.Assets) != 2 {
		t.Fatalf("len(Assets) = %d, want 2", len(got.Assets))
	}
	if got.Assets[0].ItemID != 42 || got.Assets[1].ItemID != 43 {
		t.Fatalf("asset ordering = [%d, %d], want [42, 43]", got.Assets[0].ItemID, got.Assets[1].ItemID)
	}
	if got.Assets[0].TypeID != 35 {
		t.Fatalf("deduplicated asset type id = %d, want 35", got.Assets[0].TypeID)
	}
	for _, asset := range got.Assets {
		if asset.CharacterID != 90000001 {
			t.Fatalf("CharacterID = %d, want 90000001", asset.CharacterID)
		}
		if !asset.SyncedAt.Equal(syncedAt) {
			t.Fatalf("SyncedAt = %v, want %v", asset.SyncedAt, syncedAt)
		}
		if asset.LocationType != "station" && asset.ItemID == 42 {
			t.Fatalf("LocationType = %q, want station", asset.LocationType)
		}
	}
}

func TestNormalizeAssetsSnapshot_RejectsInvalidData(t *testing.T) {
	_, err := normalizeAssetsSnapshot(storage.CharacterAssetsSnapshot{
		CharacterID: 90000001,
		Assets: []storage.CharacterAsset{
			{
				ItemID:       1,
				TypeID:       34,
				LocationID:   60003760,
				LocationType: "",
				LocationFlag: "Hangar",
				Quantity:     1,
			},
		},
	})
	if err == nil {
		t.Fatal("normalizeAssetsSnapshot() error = nil, want validation error")
	}
}

func TestNormalizeLocationIDs_DeduplicatesAndSorts(t *testing.T) {
	got, err := normalizeLocationIDs([]int64{60003760, 102030, 60003760, 999})
	if err != nil {
		t.Fatalf("normalizeLocationIDs() error = %v", err)
	}

	want := []int64{999, 102030, 60003760}
	if len(got) != len(want) {
		t.Fatalf("len(got) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %d, want %d", i, got[i], want[i])
		}
	}
}

func TestNormalizeLocationIDs_RejectsNonPositive(t *testing.T) {
	if _, err := normalizeLocationIDs([]int64{0, 123}); err == nil {
		t.Fatal("normalizeLocationIDs() error = nil, want validation error")
	}
}
