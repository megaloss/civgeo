package service

import "time"

// verifiedLocationFreshness is the maximum age of a gameplay location that can
// authorize current-position actions and placement data.
const verifiedLocationFreshness = 10 * time.Minute

// freshVerifiedLocationSQL is true only for a complete, recent verified fix
// when revalidation is not required. Keep this predicate in every proximity
// query, including locked rechecks, so all actions share one freshness policy.
const freshVerifiedLocationSQL = `NOT location_revalidation_required
	AND last_h3 IS NOT NULL AND last_lat IS NOT NULL AND last_lon IS NOT NULL
	AND verified_location_at IS NOT NULL
	AND verified_location_at >= now() - interval '10 minutes'
	AND verified_location_at <= now()`

const freshVerifiedLocationSQLP = `NOT p.location_revalidation_required
	AND p.last_h3 IS NOT NULL AND p.last_lat IS NOT NULL AND p.last_lon IS NOT NULL
	AND p.verified_location_at IS NOT NULL
	AND p.verified_location_at >= now() - interval '10 minutes'
	AND p.verified_location_at <= now()`

func verifiedLocationFreshAt(verifiedAt *time.Time, revalidationRequired bool, now time.Time) bool {
	if verifiedAt == nil || revalidationRequired {
		return false
	}
	age := now.Sub(*verifiedAt)
	return age >= 0 && age <= verifiedLocationFreshness
}
