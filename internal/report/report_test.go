package report

import (
	"testing"

	"interestrecon/internal/dates"
	"interestrecon/internal/engine"
	"interestrecon/internal/money"
	"interestrecon/internal/recon"
	"interestrecon/internal/sim"
)

// Full pipeline on a few thousand instruments:
//  1. every formula result matches its day-by-day reference on both systems;
//  2. no spurious (unregistered) causes are ever attributed;
//  3. the control product has zero differences;
//  4. unifying ACT/365F and full standardisation both reduce diff counts.
func TestFullPipeline(t *testing.T) {
	ds := sim.Generate(3000, 20261202)
	if len(ds.Instruments) != 3000 {
		t.Fatalf("generated %d instruments", len(ds.Instruments))
	}
	prodByID := map[string]sim.ProductSpec{}
	for _, p := range ds.Products {
		prodByID[p.ID] = p
	}

	// (1) Reference alignment for every instrument and both configs.
	for _, in := range ds.Instruments {
		p := prodByID[in.ProductID]
		if err := engine.CheckAll(in, engine.Calculate(in, p.ConfigA, ds.Cal)); err != nil {
			t.Fatal(err)
		}
		if err := engine.CheckAll(in, engine.Calculate(in, p.ConfigB, ds.Cal)); err != nil {
			t.Fatal(err)
		}
	}

	pf := Run(ds)

	// (2) No spurious causes.
	if len(pf.GroundTruthErrors) > 0 {
		t.Fatalf("ground-truth violations: %v (first up to 5)", firstN(pf.GroundTruthErrors, 5))
	}
	for _, ps := range pf.Products {
		if len(ps.SpuriousCauses) > 0 {
			t.Fatalf("product %s spurious causes: %v", ps.ProductID, ps.SpuriousCauses)
		}
	}

	// (3) Control product: zero diffs.
	if pf.ControlTotal == 0 {
		t.Fatal("no control instruments generated")
	}
	if pf.ControlDiff != 0 {
		t.Fatalf("control product has %d diffs, want 0", pf.ControlDiff)
	}
	if pf.DiffInstruments == 0 {
		t.Fatal("expected differences in heterogeneous portfolio")
	}

	// (4) Counterfactuals reduce diff counts; full standardisation reaches 0.
	if pf.Act365UniformDayCount.DiffInstruments >= pf.DiffInstruments {
		t.Fatalf("ACT/365F unification did not reduce diffs: %d vs %d",
			pf.Act365UniformDayCount.DiffInstruments, pf.DiffInstruments)
	}
	if pf.Act365FullStandard.DiffInstruments != 0 {
		t.Fatalf("fully standardised world has %d diffs, want 0", pf.Act365FullStandard.DiffInstruments)
	}
	t.Logf("portfolio=%d diffs=%d control=%d act365f-only-diffs=%d",
		pf.TotalInstruments, pf.DiffInstruments, pf.ControlTotal,
		pf.Act365UniformDayCount.DiffInstruments)
}

// Every non-control product's full ground-truth cause set is observed across
// its instruments. Date-dependent triggers get enough volume to fire; the
// half-even-vs-half-up rounding collision, which only occurs at exact
// half-cent points, is covered by TestRoundingCollisionForHalfEvenProducts
// and excluded from this volume-based check.
func TestAllTrueCausesObservedAtProductLevel(t *testing.T) {
	ds := sim.Generate(6000, 424242)
	pf := Run(ds)
	for _, ps := range pf.Products {
		if ps.Control {
			continue
		}
		var missing []recon.Cause
		for _, c := range ps.MissingCauses {
			if ps.ProductID == "P10" && c == recon.CauseRounding {
				continue
			}
			missing = append(missing, c)
		}
		if len(missing) > 0 {
			t.Errorf("product %s (%s) never triggered true causes: %v",
				ps.ProductID, ps.ProductName, missing)
		}
	}
	for _, c := range recon.AllCauses() {
		if pf.CauseStats[c].Instruments == 0 {
			t.Errorf("cause %s never observed portfolio-wide", c)
		}
	}
}

// Exhaustive principal search proves the ROUNDING stage attribution fires for
// the P10 half-even-vs-half-up config when an exact half-cent occurs, and
// that stage deltas still telescope.
func TestRoundingCollisionForHalfEvenProducts(t *testing.T) {
	cal := sim.BuildCNCalendar(2015, 2030)
	prods := map[string]sim.ProductSpec{}
	for _, p := range sim.Products() {
		prods[p.ID] = p
	}
	p := prods["P10"]
	fired := false
	for cents := int64(100_00_00); cents < 100_000_00_00; cents += 137 {
		in := engine.Instrument{
			ID: "probe", ProductID: p.ID, Kind: engine.Bond,
			Principal: money.FromCents(cents), RateBPS: 437,
			ValueDate: dates.MustParse("2023-03-31"), Maturity: dates.MustParse("2025-03-31"),
			Frequency: 3,
		}
		diff := recon.Compare(in, p.ConfigA, p.ConfigB, cal)
		if diff.CausesPresent[recon.CauseRounding] {
			fired = true
			// Telescoping invariant on the firing instrument.
			for _, per := range diff.Periods {
				var sum int64
				for _, c := range recon.AllCauses() {
					sum += per.StageDeltaCents[c]
				}
				if sum != per.TotalDeltaCents {
					t.Fatalf("stage deltas do not telescope on period %d", per.Index)
				}
			}
			break
		}
	}
	if !fired {
		t.Fatal("no principal produced a half-even/half-up rounding collision")
	}
}

func firstN(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
