package money

import (
	"math/big"
	"testing"
)

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic("bad rat " + s)
	}
	return r
}

func TestBookToCentsModes(t *testing.T) {
	// micros = 105000 -> 10.5 cents -> the half point.
	half := rat("105000/1")
	cases := []struct {
		r    Rounding
		want int64
	}{
		{RoundHalfUp, 11},
		{RoundHalfEven, 10}, // 10 is even
		{RoundTrunc, 10},
	}
	for _, tc := range cases {
		if c, _ := BookToCents(half, tc.r); c != tc.want {
			t.Errorf("%v: %d cents, want %d", tc.r, c, tc.want)
		}
	}
	// 11.5 -> half-even rounds to 12 (even), half-up also 12.
	oddHalf := rat("115000/1")
	if c, _ := BookToCents(oddHalf, RoundHalfEven); c != 12 {
		t.Errorf("half-even 11.5 -> %d, want 12", c)
	}
	// Negative half: half-up goes away from zero.
	negHalf := rat("-105000/1")
	if c, _ := BookToCents(negHalf, RoundHalfUp); c != -11 {
		t.Errorf("half-up -10.5 -> %d, want -11", c)
	}
	if c, _ := BookToCents(negHalf, RoundTrunc); c != -10 {
		t.Errorf("truncate -10.5 -> %d, want -10", c)
	}
}

func TestFormatCents(t *testing.T) {
	if got := FormatCents(1234); got != "12.34" {
		t.Fatal(got)
	}
	if got := FormatCents(-5); got != "-0.05" {
		t.Fatal(got)
	}
	if got := FormatCents(0); got != "0.00" {
		t.Fatal(got)
	}
}
