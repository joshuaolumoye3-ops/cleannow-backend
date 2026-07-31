package utils

import "math"

// HaversineDistance returns the great-circle distance between two points
// specified by decimal degrees latitude and longitude using the haversine formula.
// Result is returned in kilometers.
//
// The haversine formula accounts for the Earth's curvature and is suitable for
// short to medium distances. For this project the precision is sufficient.
func HaversineDistance(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusKm = 6371.0

	dLat := degreesToRadians(lat2 - lat1)
	dLng := degreesToRadians(lng2 - lng1)

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(degreesToRadians(lat1))*math.Cos(degreesToRadians(lat2))*
			math.Sin(dLng/2)*math.Sin(dLng/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusKm * c
}

func degreesToRadians(d float64) float64 {
	return d * (math.Pi / 180.0)
}
