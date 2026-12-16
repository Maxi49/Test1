package domain_test

import (
	"errors"
	"math"
	"testing"

	"airnotes/backend/internal/domain"
)

func TestEnumValidation(t *testing.T) {
	t.Run("NoteVisibility.IsValid", func(t *testing.T) {
		valid := []domain.NoteVisibility{
			domain.VisibilityPublicGlobal,
			domain.VisibilityPublicOnsite,
			domain.VisibilityFriendsOnly,
			domain.VisibilityPrivateTotal,
		}
		for _, v := range valid {
			if !v.IsValid() {
				t.Errorf("expected visibility %q to be valid", v)
			}
		}

		invalid := []domain.NoteVisibility{
			"",
			"public_global",
			"PUBLIC",
			"FRIENDS",
			"PRIVATE",
			"PUBLIC_GLOBAL ",
			"UNKNOWN",
		}
		for _, v := range invalid {
			if v.IsValid() {
				t.Errorf("expected visibility %q to be invalid", v)
			}
		}
	})

	t.Run("ImageOrigin.IsValid", func(t *testing.T) {
		valid := []domain.ImageOrigin{
			domain.ImageOriginInApp,
			domain.ImageOriginGallery,
		}
		for _, o := range valid {
			if !o.IsValid() {
				t.Errorf("expected image origin %q to be valid", o)
			}
		}

		invalid := []domain.ImageOrigin{
			"",
			"IN_APP",
			"GALLERY",
			"camera",
			"upload",
			"in_app ",
		}
		for _, o := range invalid {
			if o.IsValid() {
				t.Errorf("expected image origin %q to be invalid", o)
			}
		}
	})
}

func TestHaversineMeters(t *testing.T) {
	t.Run("identical coordinates return zero", func(t *testing.T) {
		points := []domain.Coordinates{
			{Latitude: 0, Longitude: 0},
			{Latitude: -34.603722, Longitude: -58.381592},
			{Latitude: 90, Longitude: 0},
			{Latitude: -90, Longitude: 180},
			{Latitude: 45, Longitude: -180},
		}
		for _, p := range points {
			d := domain.HaversineMeters(p, p)
			if d != 0 {
				t.Errorf("HaversineMeters(%+v, %+v) = %v, want 0", p, p, d)
			}
		}
	})

	t.Run("symmetry", func(t *testing.T) {
		a := domain.Coordinates{Latitude: -34.603722, Longitude: -58.381592}
		b := domain.Coordinates{Latitude: 40.712776, Longitude: -74.005974}
		d1 := domain.HaversineMeters(a, b)
		d2 := domain.HaversineMeters(b, a)
		if math.Abs(d1-d2) > 1e-6 {
			t.Errorf("expected symmetric distances, got %v vs %v", d1, d2)
		}
	})

	t.Run("one degree along equator", func(t *testing.T) {
		a := domain.Coordinates{Latitude: 0, Longitude: 0}
		b := domain.Coordinates{Latitude: 0, Longitude: 1}
		want := domain.EarthRadiusMeters * math.Pi / 180.0 // ~111194.9266m
		got := domain.HaversineMeters(a, b)
		if math.Abs(got-want) > 0.5 {
			t.Errorf("HaversineMeters(equator 1 deg) = %v, want ~%v", got, want)
		}
	})

	t.Run("antimeridian crossing is short great-circle distance", func(t *testing.T) {
		a := domain.Coordinates{Latitude: 0, Longitude: 179.999}
		b := domain.Coordinates{Latitude: 0, Longitude: -179.999}
		want := domain.EarthRadiusMeters * (0.002 * math.Pi / 180.0) // ~222.39m
		got := domain.HaversineMeters(a, b)
		if math.Abs(got-want) > 1.0 {
			t.Errorf("antimeridian distance = %v, want ~%v", got, want)
		}
	})

	t.Run("antipodal points equal half circumference", func(t *testing.T) {
		want := math.Pi * domain.EarthRadiusMeters // ~20015086.796m
		cases := [][2]domain.Coordinates{
			{{Latitude: 0, Longitude: 0}, {Latitude: 0, Longitude: 180}},
			{{Latitude: 90, Longitude: 0}, {Latitude: -90, Longitude: 0}},
			{{Latitude: 34.6, Longitude: -58.4}, {Latitude: -34.6, Longitude: 121.6}},
		}
		for _, pair := range cases {
			got := domain.HaversineMeters(pair[0], pair[1])
			if math.IsNaN(got) || math.Abs(got-want) > 1.0 {
				t.Errorf("antipodal distance(%+v, %+v) = %v, want ~%v", pair[0], pair[1], got, want)
			}
		}
	})

	t.Run("known real-world city distance Buenos Aires Obelisco to Plaza de Mayo", func(t *testing.T) {
		obelisco := domain.Coordinates{Latitude: -34.603722, Longitude: -58.381592}
		plazaDeMayo := domain.Coordinates{Latitude: -34.608333, Longitude: -58.371944}
		got := domain.HaversineMeters(obelisco, plazaDeMayo)
		// Expected ~1020m
		if got < 980 || got > 1060 {
			t.Errorf("Obelisco -> Plaza de Mayo = %v m, expected between 980m and 1060m", got)
		}
	})
}

func TestIsWithinProximity(t *testing.T) {
	origin := domain.Coordinates{Latitude: -34.603722, Longitude: -58.381592}
	// ~111m north (0.001 degree latitude)
	nearby := domain.Coordinates{Latitude: -34.602722, Longitude: -58.381592}
	exactDist := domain.HaversineMeters(origin, nearby)

	tests := []struct {
		name   string
		a, b   domain.Coordinates
		radius float64
		want   bool
	}{
		{"identical with zero radius", origin, origin, 0, true},
		{"identical with positive radius", origin, origin, 150, true},
		{"strictly inside radius", origin, nearby, 150, true},
		{"exact boundary is inclusive", origin, nearby, exactDist, true},
		{"strictly outside radius", origin, nearby, exactDist - 1.0, false},
		{"negative radius rejects identical points", origin, origin, -0.001, false},
		{"NaN radius returns false", origin, origin, math.NaN(), false},
		{"+Inf radius returns false", origin, origin, math.Inf(1), false},
		{"-Inf radius returns false", origin, origin, math.Inf(-1), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := domain.IsWithinProximity(tc.a, tc.b, tc.radius); got != tc.want {
				t.Errorf("IsWithinProximity(..., %v) = %v, want %v", tc.radius, got, tc.want)
			}
		})
	}
}

func TestValidateCoordinates(t *testing.T) {
	valid := []domain.Coordinates{
		{Latitude: 0, Longitude: 0},
		{Latitude: -90, Longitude: -180},
		{Latitude: 90, Longitude: 180},
		{Latitude: -90, Longitude: 180},
		{Latitude: 90, Longitude: -180},
		{Latitude: -34.603722, Longitude: -58.381592},
	}
	for _, c := range valid {
		if err := domain.ValidateCoordinates(c); err != nil {
			t.Errorf("ValidateCoordinates(%+v) unexpected error: %v", c, err)
		}
	}

	invalid := []domain.Coordinates{
		{Latitude: -90.0001, Longitude: 0},
		{Latitude: 90.0001, Longitude: 0},
		{Latitude: 0, Longitude: -180.0001},
		{Latitude: 0, Longitude: 180.0001},
		{Latitude: math.NaN(), Longitude: 0},
		{Latitude: 0, Longitude: math.NaN()},
		{Latitude: math.Inf(1), Longitude: 0},
		{Latitude: math.Inf(-1), Longitude: 0},
		{Latitude: 0, Longitude: math.Inf(1)},
		{Latitude: 0, Longitude: math.Inf(-1)},
	}
	for _, c := range invalid {
		err := domain.ValidateCoordinates(c)
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("ValidateCoordinates(%+v) = %v, want ErrInvalidInput", c, err)
		}
	}
}

func TestValidateBoundingBox(t *testing.T) {
	valid := []domain.BoundingBox{
		{MinLat: -35, MaxLat: -34, MinLng: -59, MaxLng: -58},
		{MinLat: 0, MaxLat: 0, MinLng: 0, MaxLng: 0},
		{MinLat: -90, MaxLat: 90, MinLng: -180, MaxLng: 180},
		{MinLat: 10, MaxLat: 10, MinLng: -20, MaxLng: 20},
	}
	for _, b := range valid {
		if err := domain.ValidateBoundingBox(b); err != nil {
			t.Errorf("ValidateBoundingBox(%+v) unexpected error: %v", b, err)
		}
	}

	invalid := []domain.BoundingBox{
		{MinLat: 10, MaxLat: 5, MinLng: 0, MaxLng: 10},
		{MinLat: 0, MaxLat: 10, MinLng: 20, MaxLng: 10},
		{MinLat: -91, MaxLat: 10, MinLng: 0, MaxLng: 10},
		{MinLat: 0, MaxLat: 91, MinLng: 0, MaxLng: 10},
		{MinLat: 0, MaxLat: 10, MinLng: -181, MaxLng: 10},
		{MinLat: 0, MaxLat: 10, MinLng: 0, MaxLng: 181},
		{MinLat: math.NaN(), MaxLat: 10, MinLng: 0, MaxLng: 10},
		{MinLat: 0, MaxLat: math.Inf(1), MinLng: 0, MaxLng: 10},
		{MinLat: 0, MaxLat: 10, MinLng: math.Inf(-1), MaxLng: 10},
		{MinLat: 0, MaxLat: 10, MinLng: 0, MaxLng: math.NaN()},
	}
	for _, b := range invalid {
		err := domain.ValidateBoundingBox(b)
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("ValidateBoundingBox(%+v) = %v, want ErrInvalidInput", b, err)
		}
	}
}
