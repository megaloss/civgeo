package service

import (
	"context"
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RelicSpriteEntry pairs a bundled drawable key with its curated display title.
type RelicSpriteEntry struct {
	Key         string
	DisplayName string
}

// RelicCatalog defines the 31 collectible relic sprites in canonical deterministic order
// matching PostgreSQL migration 011, Python importer, and Android RelicCatalog.
var RelicCatalog = []RelicSpriteEntry{
	{Key: "relic_amber_pendant_necklace", DisplayName: "Amber Pendant Necklace"},
	{Key: "relic_ancient_hourglass", DisplayName: "Ancient Hourglass"},
	{Key: "relic_bronze_bell", DisplayName: "Bronze Bell"},
	{Key: "relic_bronze_skeleton_key", DisplayName: "Bronze Skeleton Key"},
	{Key: "relic_bronze_spyglass", DisplayName: "Bronze Spyglass"},
	{Key: "relic_canal_compass", DisplayName: "Canal Compass"},
	{Key: "relic_cartographers_astrolabe", DisplayName: "Cartographer's Astrolabe"},
	{Key: "relic_carved_oak_shield", DisplayName: "Carved Oak Shield"},
	{Key: "relic_copper_kettle", DisplayName: "Copper Kettle"},
	{Key: "relic_cyan_crystal_prism", DisplayName: "Cyan Crystal Prism"},
	{Key: "relic_delft_blue_vase", DisplayName: "Delft Blue Vase"},
	{Key: "relic_emerald_signet_ring", DisplayName: "Emerald Signet Ring"},
	{Key: "relic_golden_compass", DisplayName: "Golden Compass"},
	{Key: "relic_golden_river_chalice", DisplayName: "Golden River Chalice"},
	{Key: "relic_golden_sickle", DisplayName: "Golden Sickle"},
	{Key: "relic_golden_tulip", DisplayName: "Golden Tulip"},
	{Key: "relic_iron_gauntlet", DisplayName: "Iron Gauntlet"},
	{Key: "relic_leather_grimoire", DisplayName: "Leather Grimoire"},
	{Key: "relic_monk_rosary", DisplayName: "Monk Rosary"},
	{Key: "relic_mossy_stone_sundial", DisplayName: "Mossy Stone Sundial"},
	{Key: "relic_obsidian_arrowhead", DisplayName: "Obsidian Arrowhead"},
	{Key: "relic_pewter_tankard", DisplayName: "Pewter Tankard"},
	{Key: "relic_polder_plowshare", DisplayName: "Polder Plowshare"},
	{Key: "relic_polder_windmill_crest", DisplayName: "Polder Windmill Crest"},
	{Key: "relic_quill_and_inkwell", DisplayName: "Quill and Inkwell"},
	{Key: "relic_scholars_ancient_scroll", DisplayName: "Scholar's Ancient Scroll"},
	{Key: "relic_scout_cloak", DisplayName: "Scout Cloak"},
	{Key: "relic_silver_wayfarer_lantern", DisplayName: "Silver Wayfarer Lantern"},
	{Key: "relic_viking_horn", DisplayName: "Viking Horn"},
	{Key: "relic_wind_vane", DisplayName: "Wind Vane"},
	{Key: "relic_winged_boots", DisplayName: "Winged Boots"},
}

var relicNameByKey = func() map[string]string {
	m := make(map[string]string, len(RelicCatalog))
	for _, entry := range RelicCatalog {
		m[entry.Key] = entry.DisplayName
	}
	return m
}()

// DeterministicRelicSpriteKey hashes osmID (falling back to findingID) using the top 28 bits of MD5
// to match migration 011 and importer/db.py.
func DeterministicRelicSpriteKey(osmID *string, findingID string) string {
	seed := findingID
	if osmID != nil && strings.TrimSpace(*osmID) != "" {
		seed = strings.TrimSpace(*osmID)
	}
	sum := md5.Sum([]byte(seed))
	top28 := binary.BigEndian.Uint32(sum[:4]) >> 4
	return RelicCatalog[int(top28)%len(RelicCatalog)].Key
}

// ResolveFindingSpriteKey returns the category pin for caches or a collectible relic key for ruins/relics.
func ResolveFindingSpriteKey(kind string, storedKey, osmID *string, findingID string) string {
	if kind == "resource_cache" {
		return "relic_treasure_chest"
	}
	if storedKey != nil && strings.TrimSpace(*storedKey) != "" {
		return strings.TrimSpace(*storedKey)
	}
	if kind != "ancient_ruin" && kind != "rare_relic" {
		return "relic_ancient_ruin_pedestal"
	}
	return DeterministicRelicSpriteKey(osmID, findingID)
}

// RelicDisplayName derives a human-readable title from spriteKey by checking the curated map first,
// then falling back to stripping "relic_" / "relic_<num>_" and title-casing words.
func RelicDisplayName(spriteKey string) string {
	trimmed := strings.TrimSpace(spriteKey)
	if name, ok := relicNameByKey[trimmed]; ok {
		return name
	}
	s := strings.TrimPrefix(trimmed, "relic_")
	parts := strings.Split(s, "_")
	if len(parts) > 1 && isAllDigits(parts[0]) {
		parts = parts[1:]
	}
	var words []string
	for _, p := range parts {
		if p == "" {
			continue
		}
		if p == "and" || p == "of" {
			if len(words) > 0 {
				words = append(words, p)
				continue
			}
		}
		words = append(words, strings.ToUpper(p[:1])+p[1:])
	}
	if len(words) == 0 {
		return "Ancient Relic"
	}
	return strings.Join(words, " ")
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// FormatRelicTitle pairs the derived relic display title with the OSM landmark name.
func FormatRelicTitle(spriteKey, landmarkName string) string {
	name := RelicDisplayName(spriteKey)
	lm := strings.TrimSpace(landmarkName)
	if lm == "" {
		return name
	}
	return fmt.Sprintf("%s of %s", name, lm)
}

// EnsureFindingSpriteKeys idempotently backfills sprite_key on any ancient_ruin / rare_relic findings
// inserted without one.
func EnsureFindingSpriteKeys(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `
		SELECT id::text, osm_id
		FROM findings
		WHERE kind IN ('ancient_ruin', 'rare_relic')
		  AND (sprite_key IS NULL OR sprite_key = '')
	`)
	if err != nil {
		return fmt.Errorf("query findings missing sprite_key: %w", err)
	}
	type rowItem struct {
		id  string
		key string
	}
	var updates []rowItem
	for rows.Next() {
		var id string
		var osmID *string
		if err := rows.Scan(&id, &osmID); err != nil {
			rows.Close()
			return err
		}
		updates = append(updates, rowItem{
			id:  id,
			key: DeterministicRelicSpriteKey(osmID, id),
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, u := range updates {
		if _, err := pool.Exec(ctx, `
			UPDATE findings
			SET sprite_key = $2
			WHERE id = $1 AND (sprite_key IS NULL OR sprite_key = '')
		`, u.id, u.key); err != nil {
			return fmt.Errorf("backfill sprite_key for finding %s: %w", u.id, err)
		}
	}
	return nil
}
