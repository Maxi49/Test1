package domain

import "math"

// EarthRadiusMeters is the mean WGS84 Earth radius in meters used by HaversineMeters.
const EarthRadiusMeters = 6371000.0

// HaversineMeters calculates the great-circle distance in meters between two WGS84 coordinates.
func HaversineMeters(a, b Coordinates) float64 {
	if a.Latitude == b.Latitude && a.Longitude == b.Longitude {
		return 0.0
	}

	const degToRad = math.Pi / 180.0
	lat1 := a.Latitude * degToRad
	lat2 := b.Latitude * degToRad
	dLat := (b.Latitude - a.Latitude) * degToRad
	dLng := (b.Longitude - a.Longitude) * degToRad

	sinDLat := math.Sin(dLat / 2)
	sinDLng := math.Sin(dLng / 2)

	h := sinDLat*sinDLat + math.Cos(lat1)*math.Cos(lat2)*sinDLng*sinDLng
	// Guard against floating-point overshoot (>1.0) at antipodal points so Sqrt(1-h) never yields NaN.
	if h > 1.0 {
		h = 1.0
	} else if h < 0.0 {
		h = 0.0
	}

	c := 2.0 * math.Atan2(math.Sqrt(h), math.Sqrt(1.0-h))
	return EarthRadiusMeters * c
}

// IsWithinProximity reports whether coordinates a and b are within radiusMeters (inclusive).
func IsWithinProximity(a, b Coordinates, radiusMeters float64) bool {
	if radiusMeters < 0 || math.IsNaN(radiusMeters) || math.IsInf(radiusMeters, 0) {
		return false
	}
	if ValidateCoordinates(a) != nil || ValidateCoordinates(b) != nil {
		return false
	}
	dist := HaversineMeters(a, b)
	return !math.IsNaN(dist) && dist <= radiusMeters
}

// ValidateCoordinates validates that lat is within [-90, 90], lng is within [-180, 180], and neither is NaN/Inf.
func ValidateCoordinates(c Coordinates) error {
	if math.IsNaN(c.Latitude) || math.IsInf(c.Latitude, 0) ||
		math.IsNaN(c.Longitude) || math.IsInf(c.Longitude, 0) {
		return ErrInvalidInput
	}
	if c.Latitude < -90.0 || c.Latitude > 90.0 || c.Longitude < -180.0 || c.Longitude > 180.0 {
		return ErrInvalidInput
	}
	return nil
}

// ValidateBoundingBox validates that all viewport corners are valid coordinates and MinLat <= MaxLat, MinLng <= MaxLng.
func ValidateBoundingBox(box BoundingBox) error {
	if err := ValidateCoordinates(Coordinates{Latitude: box.MinLat, Longitude: box.MinLng}); err != nil {
		return err
	}
	if err := ValidateCoordinates(Coordinates{Latitude: box.MaxLat, Longitude: box.MaxLng}); err != nil {
		return err
	}
	if box.MinLat > box.MaxLat || box.MinLng > box.MaxLng {
		return ErrInvalidInput
	}
	return nil
}
