package modindex

import "math"

// fit is the mean and the population standard deviation of ln(1 + value)
// over values.
type fit struct{ mean, deviation float64 }

func newFit(values []float64) fit {
	if len(values) == 0 {
		return fit{}
	}
	var f fit
	for _, v := range values {
		f.mean += math.Log(1 + v)
	}
	f.mean /= float64(len(values))
	for _, v := range values {
		d := math.Log(1+v) - f.mean
		f.deviation += d * d
	}
	f.deviation = math.Sqrt(f.deviation / float64(len(values)))
	return f
}

// z is how many deviations ln(1 + value) is above the mean; 0 when the
// values do not differ.
func (f fit) z(value float64) float64 {
	if f.deviation <= 0 {
		return 0
	}
	return (math.Log(1+value) - f.mean) / f.deviation
}

// PopularityScores is how popular each mod of the catalogue index is, as
// levimc.org/mods computes it: with z(x) = (ln(1 + x) - mean) / sd over the
// mods, the mean of z of the stars (fitted on every mod) and z of the
// downloads (fitted on the mods that have a count; a mod without one takes
// z of its stars for both), rounded half up to three decimals. downloads[i]
// is nil when the index gives no count for the mod.
func PopularityScores(stars []float64, downloads []*float64) []float64 {
	starFit := newFit(stars)
	var counts []float64
	for _, d := range downloads {
		if d != nil {
			counts = append(counts, *d)
		}
	}
	downloadFit := newFit(counts)
	out := make([]float64, len(stars))
	for i, s := range stars {
		ofStars := starFit.z(s)
		ofDownloads := ofStars
		if i < len(downloads) && downloads[i] != nil {
			ofDownloads = downloadFit.z(*downloads[i])
		}
		out[i] = math.Floor((ofStars+ofDownloads)/2*1000+0.5) / 1000
	}
	return out
}
