package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"civ-server/internal/service"
)

func TestLocationDecoderRejectsSimulatedAndElapsedTimeFields(t *testing.T) {
	for _, body := range []string{
		`{"lat":52,"lon":4,"accuracy_m":10,"simulated":true}`,
		`{"lat":52,"lon":4,"accuracy_m":10,"elapsed_seconds":1000}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/location", strings.NewReader(body))
		var destination service.LocationRequest
		if err := decodeJSON(req, &destination); err == nil {
			t.Fatalf("client-controlled field accepted in %s", body)
		}
	}
}

func TestLocationDecoderRejectsTrailingJSON(t *testing.T) {
	for _, body := range []string{
		`{"lat":52,"lon":4,"accuracy_m":10} {"lat":53,"lon":5,"accuracy_m":10}`,
		`{"lat":52,"lon":4,"accuracy_m":10} garbage`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/location", strings.NewReader(body))
		var destination service.LocationRequest
		if err := decodeJSON(req, &destination); err == nil {
			t.Fatalf("trailing JSON accepted in %s", body)
		}
	}
}
