package geo

import (
	"fmt"
	"math"

	"civ-server/internal/domain"
	"github.com/uber/h3-go/v4"
)

const (
	ResPlayable     = 10
	ResRegionBucket = 7
)

// LatLngToCell converts WGS84 coordinates into an H3 Resolution 10 index string.
func LatLngToCell(lat, lon float64) (string, error) {
	cell, err := h3.LatLngToCell(h3.NewLatLng(lat, lon), ResPlayable)
	if err != nil {
		return "", fmt.Errorf("latlng to cell: %w", err)
	}
	return cell.String(), nil
}

func parseCell(h3Index string) (h3.Cell, error) {
	cell := h3.Cell(h3.IndexFromString(h3Index))
	if !cell.IsValid() {
		return 0, fmt.Errorf("invalid h3 cell %q", h3Index)
	}
	return cell, nil
}

// ParentCell returns the Resolution 7 parent bucket for an H3 cell index.
func ParentCell(h3Index string) (string, error) {
	cell, err := parseCell(h3Index)
	if err != nil {
		return "", err
	}
	parent, err := cell.Parent(ResRegionBucket)
	if err != nil {
		return "", fmt.Errorf("cell parent: %w", err)
	}
	return parent.String(), nil
}

// GridDisk returns all valid H3 cells within k steps of h3Index (inclusive).
func GridDisk(h3Index string, k int) ([]string, error) {
	cell, err := parseCell(h3Index)
	if err != nil {
		return nil, err
	}
	disk, err := cell.GridDisk(k)
	if err != nil {
		return nil, fmt.Errorf("grid disk: %w", err)
	}
	out := make([]string, len(disk))
	for i, c := range disk {
		out[i] = c.String()
	}
	return out, nil
}

// GridDistance returns the H3 grid distance between two cells of the same resolution.
func GridDistance(a, b string) (int, error) {
	ca, err := parseCell(a)
	if err != nil {
		return 0, err
	}
	cb, err := parseCell(b)
	if err != nil {
		return 0, err
	}
	dist, err := h3.GridDistance(ca, cb)
	if err != nil {
		return 0, fmt.Errorf("grid distance: %w", err)
	}
	return dist, nil
}

// CellCenter returns the center WGS84 coordinates of an H3 cell.
func CellCenter(h3Index string) (domain.LatLng, error) {
	cell, err := parseCell(h3Index)
	if err != nil {
		return domain.LatLng{}, err
	}
	ll, err := cell.LatLng()
	if err != nil {
		return domain.LatLng{}, fmt.Errorf("cell latlng: %w", err)
	}
	return domain.LatLng{Lat: ll.Lat, Lon: ll.Lng}, nil
}

// CellBoundary returns the polygon vertices of an H3 cell in WGS84.
func CellBoundary(h3Index string) ([]domain.LatLng, error) {
	cell, err := parseCell(h3Index)
	if err != nil {
		return nil, err
	}
	b, err := cell.Boundary()
	if err != nil {
		return nil, fmt.Errorf("cell boundary: %w", err)
	}
	out := make([]domain.LatLng, len(b))
	for i, pt := range b {
		out[i] = domain.LatLng{Lat: pt.Lat, Lon: pt.Lng}
	}
	return out, nil
}

// HaversineMeters calculates the great-circle distance in meters between two WGS84 points.
func HaversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusM = 6371000.0
	rad := math.Pi / 180.0
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*rad)*math.Cos(lat2*rad)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusM * c
}
