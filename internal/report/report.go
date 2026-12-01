// Package report runs the full portfolio reconciliation over a simulated
// dataset, aggregates difference sources by product, validates the attribution
// against the ground-truth convention masks, and runs the "both systems on
// ACT/365F" counterfactual comparison.
package report

import (
	"sort"

	"interestrecon/internal/calendar"
	"interestrecon/internal/daycount"
	"interestrecon/internal/engine"
	"interestrecon/internal/money"
	"interestrecon/internal/recon"
	"interestrecon/internal/schedule"
	"interestrecon/internal/sim"
)

// CauseStat aggregates one cause across the portfolio.
type CauseStat struct {
	Cause       recon.Cause
	Instruments int   // instruments where this cause contributed
	PeriodHits  int   // period rows with a non-zero stage delta
	AbsCents    int64 // absolute money attributed to this cause, cents
	SignedCents int64 // signed money (B-A), cents
}

// ProductStat is the per-product roll-up.
type ProductStat struct {
	ProductID    string
	ProductName  string
	Count        int
	DiffCount    int
	Control      bool
	Causes       map[recon.Cause]*CauseStat
	TotalAbsDiff int64 // cents
	TrueCauses   []recon.Cause
	// Validation of attribution vs recorded ground truth.
	MissingCauses  []recon.Cause // true causes never observed
	SpuriousCauses []recon.Cause // observed causes not in the true set
	// Recommended unified convention.
	Recommendation engine.Config
}

// Counterfactual compares two worlds for every instrument.
type Counterfactual struct {
	Label           string
	DiffInstruments int
	TotalAbsDelta   int64 // cents
}

// Portfolio is the complete reconciliation output.
type Portfolio struct {
	TotalInstruments int
	DiffInstruments  int
	ControlTotal     int
	ControlDiff      int
	Products         []*ProductStat
	CauseStats       map[recon.Cause]*CauseStat
	// Ground-truth validation across the whole portfolio.
	GroundTruthErrors []string
	// Both sides on ACT/365F, keeping each side's other settings.
	Act365UniformDayCount Counterfactual
	// Both sides on a single fully standardised config.
	Act365FullStandard Counterfactual
	StandardConfig     engine.Config
}

// Run executes the whole reconciliation.
func Run(ds sim.Dataset) *Portfolio {
	prodByID := map[string]sim.ProductSpec{}
	for _, p := range ds.Products {
		prodByID[p.ID] = p
	}

	standard := engine.Config{
		Name: "unified", DayCount: daycount.Act365F, EOM: schedule.EOMClamp,
		PayBDC: calendar.BDCFollowing, AdjustAccrual: true, Rounding: money.RoundHalfUp,
	}

	pf := &Portfolio{
		TotalInstruments: len(ds.Instruments),
		CauseStats:       map[recon.Cause]*CauseStat{},
		StandardConfig:   standard,
	}
	for _, c := range recon.AllCauses() {
		pf.CauseStats[c] = &CauseStat{Cause: c}
	}
	prodStat := map[string]*ProductStat{}
	for _, p := range ds.Products {
		ps := &ProductStat{
			ProductID: p.ID, ProductName: p.Name, Control: len(p.TrueCauses) == 0,
			Causes:         map[recon.Cause]*CauseStat{},
			TrueCauses:     append([]recon.Cause(nil), p.TrueCauses...),
			Recommendation: recommend(p),
		}
		for _, c := range recon.AllCauses() {
			ps.Causes[c] = &CauseStat{Cause: c}
		}
		prodStat[p.ID] = ps
		pf.Products = append(pf.Products, ps)
	}

	for _, in := range ds.Instruments {
		p := prodByID[in.ProductID]
		diff := recon.Compare(in, p.ConfigA, p.ConfigB, ds.Cal)
		ps := prodStat[in.ProductID]
		ps.Count++

		hasDiff := diff.TotalDelta != 0 || len(diff.CausesPresent) > 0 || diff.ExtraPeriods != 0
		if hasDiff {
			pf.DiffInstruments++
			ps.DiffCount++
		}
		if ps.Control {
			pf.ControlTotal++
			if hasDiff {
				pf.ControlDiff++
			}
		}
		absD := abs64(diff.TotalDelta)
		ps.TotalAbsDiff += absD

		// Cause aggregation.
		for _, c := range recon.AllCauses() {
			d := diff.CauseCents[c]
			if d != 0 || diff.CausesPresent[c] {
				pf.CauseStats[c].Instruments++
				ps.Causes[c].Instruments++
			}
			if d != 0 {
				pf.CauseStats[c].AbsCents += abs64(d)
				pf.CauseStats[c].SignedCents += d
				ps.Causes[c].AbsCents += abs64(d)
				ps.Causes[c].SignedCents += d
				pf.CauseStats[c].PeriodHits++
				ps.Causes[c].PeriodHits++
			}
		}

		validateGroundTruth(in.ID, p, diff, pf)

		// Counterfactual 1: only day count unified to ACT/365F.
		a2, b2 := p.ConfigA, p.ConfigB
		a2.DayCount, b2.DayCount = daycount.Act365F, daycount.Act365F
		d2 := recon.Compare(in, a2, b2, ds.Cal)
		if d2.TotalDelta != 0 || len(d2.CausesPresent) > 0 {
			pf.Act365UniformDayCount.DiffInstruments++
		}
		pf.Act365UniformDayCount.TotalAbsDelta += abs64(d2.TotalDelta)

		// Counterfactual 2: one fully standard config on both sides.
		d3 := recon.Compare(in, standard, standard, ds.Cal)
		if d3.TotalDelta != 0 || len(d3.CausesPresent) > 0 {
			pf.Act365FullStandard.DiffInstruments++
		}
		pf.Act365FullStandard.TotalAbsDelta += abs64(d3.TotalDelta)
	}
	pf.Act365UniformDayCount.Label = "两边都改 ACT/365F（其他口径保留）"
	pf.Act365FullStandard.Label = "两边统一为推荐标准口径"

	sort.Slice(pf.Products, func(i, j int) bool { return pf.Products[i].ProductID < pf.Products[j].ProductID })
	for _, ps := range pf.Products {
		truth := map[recon.Cause]bool{}
		for _, c := range ps.TrueCauses {
			truth[c] = true
		}
		seen := map[recon.Cause]bool{}
		for _, c := range recon.AllCauses() {
			if ps.Causes[c].Instruments > 0 {
				seen[c] = true
			}
		}
		for _, c := range ps.TrueCauses {
			if !seen[c] {
				ps.MissingCauses = append(ps.MissingCauses, c)
			}
		}
		for c := range seen {
			if !truth[c] && !ps.Control {
				ps.SpuriousCauses = append(ps.SpuriousCauses, c)
			}
		}
	}
	return pf
}

// recommend chooses the unified convention for a product: standard default,
// preserving the day-count convention the two systems already share (if any)
// and selecting the fund side's holiday adjustment as the target.
func recommend(p sim.ProductSpec) engine.Config {
	cfg := engine.Config{
		Name: "unified", DayCount: daycount.Act365F, EOM: schedule.EOMClamp,
		PayBDC: calendar.BDCFollowing, AdjustAccrual: true, Rounding: money.RoundHalfUp,
	}
	if p.ConfigA.DayCount == p.ConfigB.DayCount {
		cfg.DayCount = p.ConfigA.DayCount
	}
	if p.ConfigA.PayBDC == p.ConfigB.PayBDC {
		cfg.PayBDC = p.ConfigA.PayBDC
	}
	return cfg
}

func validateGroundTruth(id string, p sim.ProductSpec, diff recon.InstrumentDiff, pf *Portfolio) {
	truth := map[recon.Cause]bool{}
	for _, c := range p.TrueCauses {
		truth[c] = true
	}
	// Only check instruments that actually exercise the differing setting;
	// e.g. an EOM difference is invisible when no period lands on month end.
	for c := range diff.CausesPresent {
		if !truth[c] {
			pf.GroundTruthErrors = append(pf.GroundTruthErrors,
				id+": 归因出未登记的原因 "+string(c))
		}
	}
	for _, c := range p.TrueCauses {
		// Missing causes at instrument level are tolerated (date dependent);
		// product-level missingness is checked on the aggregate.
		_ = c
	}
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
