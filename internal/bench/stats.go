package bench

import (
	"math"
	"slices"
)

// Rate is how often something happened, with the range in which the true rate probably is.
type Rate struct {
	N    int     `json:"n"`
	Of   int     `json:"of"`
	Rate float64 `json:"rate"`
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

const z = 1.959964 // 95 %

// rate has a Wilson interval: it stays honest with few runs, and with 0 or all of them.
func rate(n, of int) Rate {
	if of == 0 {
		return Rate{High: 1}
	}
	p, m := float64(n)/float64(of), float64(of)
	middle, half, all := p+z*z/(2*m), z*math.Sqrt(p*(1-p)/m+z*z/(4*m*m)), 1+z*z/m
	r := Rate{N: n, Of: of, Rate: p, Low: (middle - half) / all, High: (middle + half) / all}
	if n == 0 { // else a rest of the arithmetic
		r.Low = 0
	}
	if n == of {
		r.High = 1
	}
	return r
}

// difference is b - a, with Newcombe's interval, which is made of the two of Wilson.
func difference(a, b Rate) (d, low, high float64) {
	d = b.Rate - a.Rate
	return d, d - math.Hypot(b.Rate-b.Low, a.High-a.Rate), d + math.Hypot(b.High-b.Rate, a.Rate-a.Low)
}

// needed is how many runs each side takes to show a difference as big as this one, four times out of five.
func needed(a, b Rate) int {
	d := b.Rate - a.Rate
	return int(math.Ceil(7.85 * (a.Rate*(1-a.Rate) + b.Rate*(1-b.Rate)) / (d * d)))
}

func median(list []float64) float64 {
	if len(list) == 0 {
		return 0
	}
	list = slices.Sorted(slices.Values(list))
	n := len(list)
	return (list[(n-1)/2] + list[n/2]) / 2
}
