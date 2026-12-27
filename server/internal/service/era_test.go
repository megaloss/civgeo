package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"civ-server/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestBuildEraProgressThresholds(t *testing.T) {
	tests := []struct {
		score     int
		era       int
		name      string
		next      int
		nextName  string
		nextScore int
		toNext    int
		percent   float64
	}{
		{score: -5, era: 1, name: "Settler", next: 2, nextName: "Pioneer", nextScore: 100, toNext: 100, percent: 0},
		{score: 0, era: 1, name: "Settler", next: 2, nextName: "Pioneer", nextScore: 100, toNext: 100, percent: 0},
		{score: 99, era: 1, name: "Settler", next: 2, nextName: "Pioneer", nextScore: 100, toNext: 1, percent: 99},
		{score: 100, era: 2, name: "Pioneer", next: 3, nextName: "Founder", nextScore: 300, toNext: 200, percent: 0},
		{score: 299, era: 2, name: "Pioneer", next: 3, nextName: "Founder", nextScore: 300, toNext: 1, percent: 99.5},
		{score: 300, era: 3, name: "Founder", next: 4, nextName: "Governor", nextScore: 1000, toNext: 700, percent: 0},
		{score: 650, era: 3, name: "Founder", next: 4, nextName: "Governor", nextScore: 1000, toNext: 350, percent: 50},
		{score: 1000, era: 4, name: "Governor", next: 5, nextName: "Sovereign", nextScore: 2500, toNext: 1500, percent: 0},
		{score: 2500, era: 5, name: "Sovereign", next: 6, nextName: "Luminary", nextScore: 5000, toNext: 2500, percent: 0},
		{score: 5000, era: 6, name: "Luminary", next: 7, nextName: "Eternal", nextScore: 10000, toNext: 5000, percent: 0},
		{score: 10000, era: 7, name: "Eternal", next: 8, nextName: "Starlight", nextScore: 20000, toNext: 10000, percent: 0},
		{score: 15000, era: 7, name: "Eternal", next: 8, nextName: "Starlight", nextScore: 20000, toNext: 5000, percent: 50},
		{score: 20000, era: 8, name: "Starlight", next: 9, nextName: "Mythic", nextScore: 40000, toNext: 20000, percent: 0},
		{score: 75000, era: 10, name: "Celestial", next: 11, nextName: "Celestial II", nextScore: 100000, toNext: 25000, percent: 0},
		{score: 112500, era: 11, name: "Celestial II", next: 12, nextName: "Celestial III", nextScore: 125000, toNext: 12500, percent: 50},
	}
	for _, tc := range tests {
		p := BuildEraProgress(tc.score)
		if p.Era != tc.era || p.Name != tc.name || p.NextEra != tc.next || p.NextEraName != tc.nextName ||
			p.NextThreshold != tc.nextScore || p.ScoreToNext != tc.toNext || p.ProgressPercent != tc.percent {
			t.Errorf("score %d: got %+v", tc.score, p)
		}
		if p.EraScore != max(0, tc.score) {
			t.Errorf("score %d: cumulative score changed to %d", tc.score, p.EraScore)
		}
	}
}

func TestRewardsDueAtScoreBoundariesAndMultiEraJump(t *testing.T) {
	none := map[int]bool{}
	if got := rewardsDueAtScore(99, none); len(got) != 0 {
		t.Fatalf("score 99 granted rewards: %+v", got)
	}
	if got := rewardsDueAtScore(100, none); len(got) != 1 || got[0].era != 2 {
		t.Fatalf("score 100: got %+v, want Pioneer only", got)
	}
	if got := rewardsDueAtScore(299, none); len(got) != 1 || got[0].era != 2 {
		t.Fatalf("score 299: got %+v, want Pioneer only", got)
	}
	if got := rewardsDueAtScore(300, none); len(got) != 2 || got[0].era != 2 || got[1].era != 3 {
		t.Fatalf("score 300: got %+v, want Pioneer then Founder", got)
	}

	claimedPioneer := map[int]bool{2: true}
	if got := rewardsDueAtScore(300, claimedPioneer); len(got) != 1 || got[0].era != 3 {
		t.Fatalf("claimed Pioneer: got %+v, want Founder only", got)
	}
	claimedBoth := map[int]bool{2: true, 3: true}
	if got := rewardsDueAtScore(300, claimedBoth); len(got) != 0 {
		t.Fatalf("claimed rewards granted again after reset/replay: %+v", got)
	}
	if got := rewardsDueAtScore(0, claimedBoth); len(got) != 0 {
		t.Fatalf("reset score granted permanent rewards again: %+v", got)
	}
}

func TestEraRewardTotals(t *testing.T) {
	var total domain.Resources
	for _, spec := range rewardsDueAtScore(300, map[int]bool{}) {
		total = total.Add(spec.reward)
	}
	want := domain.Resources{Food: 20, Wood: 30, Stone: 30, Science: 35}
	if total != want {
		t.Fatalf("multi-era reward total: got %+v, want %+v", total, want)
	}
}

type fakeEraQuerier struct {
	score          int
	resources      domain.Resources
	claimed        map[int]bool
	resourceWrites int
}

func (f *fakeEraQuerier) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (f *fakeEraQuerier) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return &fakeEraRow{querier: f}
}

func (f *fakeEraQuerier) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	switch {
	case strings.Contains(sql, "INSERT INTO player_era_rewards"):
		era := args[1].(int)
		if f.claimed[era] {
			return pgconn.NewCommandTag("INSERT 0 0"), nil
		}
		f.claimed[era] = true
		return pgconn.NewCommandTag("INSERT 0 1"), nil
	case strings.Contains(sql, "UPDATE players SET resources"):
		var resources domain.Resources
		if err := json.Unmarshal(args[0].([]byte), &resources); err != nil {
			return pgconn.CommandTag{}, err
		}
		f.resources = resources
		f.resourceWrites++
		return pgconn.NewCommandTag("UPDATE 1"), nil
	default:
		return pgconn.CommandTag{}, nil
	}
}

type fakeEraRow struct {
	querier *fakeEraQuerier
}

func (r *fakeEraRow) Scan(dest ...any) error {
	resources, err := json.Marshal(r.querier.resources)
	if err != nil {
		return err
	}
	claimed := make([]int, 0, len(r.querier.claimed))
	for era, ok := range r.querier.claimed {
		if ok {
			claimed = append(claimed, era)
		}
	}
	claimedRaw, err := json.Marshal(claimed)
	if err != nil {
		return err
	}
	*(dest[0].(*int)) = r.querier.score
	*(dest[1].(*[]byte)) = resources
	*(dest[2].(*[]byte)) = claimedRaw
	return nil
}

func TestGrantEraRewardsMultiEraAndResetReplay(t *testing.T) {
	q := &fakeEraQuerier{score: 300, claimed: map[int]bool{}}
	granted, err := grantEraRewards(context.Background(), q, "player-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(granted) != 2 || granted[0].era != 2 || granted[1].era != 3 {
		t.Fatalf("got grants %+v, want Pioneer then Founder", granted)
	}
	want := domain.Resources{Food: 20, Wood: 30, Stone: 30, Science: 35}
	if q.resources != want {
		t.Fatalf("resources after multi-era jump: got %+v, want %+v", q.resources, want)
	}
	if !q.claimed[2] || !q.claimed[3] || q.resourceWrites != 1 {
		t.Fatalf("claims/writes after jump: claimed=%v writes=%d", q.claimed, q.resourceWrites)
	}

	// Account Reset changes score/inventory but deliberately retains claim marks.
	q.score = 0
	q.resources = domain.Resources{Food: 20, Wood: 20, Stone: 10}
	granted, err = grantEraRewards(context.Background(), q, "player-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(granted) != 0 || q.resourceWrites != 1 {
		t.Fatalf("reset replay granted %+v with %d total writes", granted, q.resourceWrites)
	}

	// Reaching the old thresholds again still cannot claim either reward twice.
	q.score = 300
	granted, err = grantEraRewards(context.Background(), q, "player-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(granted) != 0 || q.resourceWrites != 1 {
		t.Fatalf("duplicate replay granted %+v with %d total writes", granted, q.resourceWrites)
	}
}

func TestGrantEraRewardsSkipsPreviouslyClaimedEra(t *testing.T) {
	q := &fakeEraQuerier{score: 300, claimed: map[int]bool{2: true}}
	granted, err := grantEraRewards(context.Background(), q, "player-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(granted) != 1 || granted[0].era != 3 {
		t.Fatalf("got grants %+v, want Founder only", granted)
	}
	want := domain.Resources{Food: 20, Wood: 20, Stone: 20, Science: 25}
	if q.resources != want {
		t.Fatalf("resources: got %+v, want %+v", q.resources, want)
	}
}
