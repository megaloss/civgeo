package service

import (
	"fmt"
	"math"
	"net/http"
	"time"

	"civ-server/internal/config"
	"civ-server/internal/geo"
)

const (
	// Android profiles report every 6s/10s/15s. A 90-second window covers
	// pocket/screen-off scheduling jitter without allowing long unseen teleports.
	maxLocationReportGap = 90 * time.Second
	// Strongest creditable cycling buff is 9.25m/s. A 15m/s ceiling plus a 30m
	// GPS jitter buffer prevents false rejections from short urban bounce spikes,
	// while distance credit stays capped at walking/cycling speed.
	maxCredibleMovementSpeedMPS = 15.0
	gpsJitterGraceM             = 30.0
)

// LocationRequest is sent periodically by the mobile client. The server derives
// elapsed time from its own last_reported_at value; clients cannot supply it.
type LocationRequest struct {
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	AccuracyM float64 `json:"accuracy_m"`
	SinceSeq  int64   `json:"since_seq"`
}

type movementDecision struct {
	accepted       bool
	rebaseline     bool
	distanceM      float64
	elapsedSeconds float64
}

// validateMovement checks every subsequent fix against the server-held previous fix.
// First fixes establish a baseline without rewards.
func validateMovement(cfg config.Config, previousLat, previousLon *float64, previousAt *time.Time, previousH3, currentH3 string, req LocationRequest, now time.Time) (movementDecision, error) {
	if previousLat == nil || previousLon == nil || previousAt == nil || previousH3 == "" {
		return movementDecision{rebaseline: true}, nil
	}
	elapsedDuration := now.Sub(*previousAt)
	elapsed := elapsedDuration.Seconds()
	if math.IsNaN(elapsed) || math.IsInf(elapsed, 0) || elapsed <= 0 {
		return movementDecision{}, newAppError(http.StatusUnprocessableEntity, "impossible_movement", "location timestamp must be later than the previous report")
	}
	// Average speed over an arbitrarily long silent gap is not a continuous path.
	// Revalidation can clear only a nearby fix; a distant report cannot move trust.
	if elapsedDuration > maxLocationReportGap {
		return movementDecision{rebaseline: true, elapsedSeconds: elapsed}, nil
	}
	distance := geo.HaversineMeters(*previousLat, *previousLon, req.Lat, req.Lon)
	if math.IsNaN(distance) || math.IsInf(distance, 0) {
		return movementDecision{}, newAppError(http.StatusBadRequest, "invalid_coordinates", "invalid movement distance")
	}

	// Bound displacement independently of configurable outer speed and credit
	// calculations. Include a 30m GPS jitter buffer so brief urban bounce spikes
	// do not trigger false rejections; distance credit stays capped separately.
	if distance > maxCredibleMovementSpeedMPS*elapsed+gpsJitterGraceM {
		return movementDecision{}, newAppError(http.StatusUnprocessableEntity, "impossible_movement", "movement exceeds credible distance for report interval")
	}

	// Validate speed and H3 travel before ignoring GPS noise. Otherwise a client
	// could split a teleport into many sub-15m reports and bypass both checks.
	if !cfg.DevMode {
		maxSpeed := cfg.MaxSpeedMPS
		if maxSpeed <= 0 {
			maxSpeed = 35
		}
		if distance/elapsed > maxSpeed {
			return movementDecision{}, newAppError(http.StatusUnprocessableEntity, "impossible_movement", "movement speed exceeds allowed limit")
		}
		jump, err := geo.GridDistance(previousH3, currentH3)
		if err != nil {
			return movementDecision{}, newAppError(http.StatusBadRequest, "invalid_coordinates", "invalid previous or current H3 cell")
		}
		// H3 res-10 cells are about 65m across. Bound impossible short teleports
		// independently of the distance allowance used for normal GPS noise.
		maxJump := int(math.Ceil((maxCredibleMovementSpeedMPS*elapsed+gpsJitterGraceM)/45.0)) + 2
		if maxJump < 1 {
			maxJump = 1
		}
		if jump > maxJump {
			return movementDecision{}, newAppError(http.StatusUnprocessableEntity, "impossible_movement", fmt.Sprintf("movement crosses too many H3 cells for elapsed time (%d > %d)", jump, maxJump))
		}
	}

	// Every sub-15m report is noise, including cell crossings. The baseline does
	// not advance for noise, so later reports are checked against cumulative travel.
	if distance < 15 {
		return movementDecision{distanceM: distance, elapsedSeconds: elapsed}, nil
	}
	return movementDecision{accepted: true, distanceM: distance, elapsedSeconds: elapsed}, nil
}
