package elo

import "math"

func ExpectedScore(ratingA int, ratingB int) float64 {
	return 1.0 / (1.0 + math.Pow(10, float64(ratingB-ratingA)/400.0))
}

func Apply(ratingA int, ratingB int, scoreA float64, k int) (int, int) {
	newA := int(math.Round(float64(ratingA) + float64(k)*(scoreA-ExpectedScore(ratingA, ratingB))))
	newB := int(math.Round(float64(ratingB) + float64(k)*((1.0-scoreA)-ExpectedScore(ratingB, ratingA))))
	if newA < 0 {
		newA = 0
	}
	if newB < 0 {
		newB = 0
	}
	return newA, newB
}
