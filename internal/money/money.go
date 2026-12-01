// Package money holds exact monetary types used by the interest engine.
//
// Amounts are stored as integer micro-units (1 currency unit = 1_000_000
// micros) so that a cent (1/100) is represented exactly. Intermediate
// interest is a big.Rat of micro-units and is only rounded when an amount is
// "booked" to cent precision, which makes rounding behaviour an explicit,
// attributable step rather than hidden floating-point noise.
package money

import (
	"math/big"
)

// MicrosPerUnit is the internal scale.
const MicrosPerUnit int64 = 1_000_000

// MicrosPerCent is the number of micro-units in one cent.
const MicrosPerCent int64 = 10_000

// Amount is an exact monetary amount in micro-units (signed).
type Amount int64

// FromCents builds an Amount from cent-units (e.g. 1234 -> 12.34).
func FromCents(cents int64) Amount { return Amount(cents * MicrosPerCent) }

// Cents returns the amount truncated toward zero in cent-units. Use the
// rounding helpers when the booked (cent-rounded) value is required.
func (a Amount) Cents() int64 { return int64(a) / MicrosPerCent }

// Micros returns the raw internal value.
func (a Amount) Micros() int64 { return int64(a) }

// Rounding selects how a fractional cent is handled at booking time.
type Rounding int

const (
	// RoundHalfUp rounds halves away from zero. Common in loan systems.
	RoundHalfUp Rounding = iota
	// RoundHalfEven is banker's rounding (round half to even).
	RoundHalfEven
	// RoundTrunc truncates toward zero.
	RoundTrunc
)

// String labels for API/UI use.
func (r Rounding) String() string {
	switch r {
	case RoundHalfUp:
		return "HALF_UP"
	case RoundHalfEven:
		return "HALF_EVEN"
	case RoundTrunc:
		return "TRUNCATE"
	default:
		return "UNKNOWN"
	}
}

// RoundingFromName parses a rounding name; unknown names default to HalfUp.
func RoundingFromName(s string) Rounding {
	switch s {
	case "HALF_EVEN":
		return RoundHalfEven
	case "TRUNCATE":
		return RoundTrunc
	default:
		return RoundHalfUp
	}
}

var (
	microsPerCentRat = big.NewRat(MicrosPerCent, 1)
	oneHalfRat       = big.NewRat(1, 2)
)

// BookToCents rounds the exact micro-unit amount to whole cents and returns
// both the cent count and the corresponding exact Amount.
func BookToCents(micros *big.Rat, how Rounding) (cents int64, booked Amount) {
	neg := micros.Num().Sign() < 0
	abs := new(big.Rat).Set(micros)
	if neg {
		abs.Neg(abs)
	}
	centValue := new(big.Rat).Quo(abs, microsPerCentRat) // |value| in cents, >= 0
	q, f := new(big.Int).QuoRem(centValue.Num(), centValue.Denom(), new(big.Int))
	frac := new(big.Rat).SetFrac(f, centValue.Denom())
	cmpHalf := frac.Cmp(oneHalfRat)

	var bump bool
	switch how {
	case RoundTrunc:
		bump = false
	case RoundHalfEven:
		if cmpHalf > 0 {
			bump = true
		} else if cmpHalf == 0 {
			bump = q.Bit(0) == 1
		}
	default: // RoundHalfUp
		bump = cmpHalf >= 0
	}
	if bump {
		q.Add(q, big.NewInt(1))
	}
	cents = q.Int64()
	if neg {
		cents = -cents
	}
	return cents, Amount(cents * MicrosPerCent)
}

// RatMicros builds a big.Rat from an Amount in micro-units.
func (a Amount) RatMicros() *big.Rat {
	return big.NewRat(int64(a), 1)
}

// FormatCents renders cent-units as a fixed 2-decimal string.
func FormatCents(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole, frac := cents/100, cents%100
	var buf [32]byte
	i := len(buf)
	// fraction (two digits)
	for k := 0; k < 2; k++ {
		i--
		buf[i] = byte('0' + frac%10)
		frac /= 10
	}
	i--
	buf[i] = '.'
	if whole == 0 {
		i--
		buf[i] = '0'
	}
	for whole > 0 {
		i--
		buf[i] = byte('0' + whole%10)
		whole /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
