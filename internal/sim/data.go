package sim

import (
	"fmt"
	"math/rand/v2"
	"time"

	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
	"interestrecon/internal/daycount"
	"interestrecon/internal/engine"
	"interestrecon/internal/money"
	"interestrecon/internal/recon"
	"interestrecon/internal/schedule"
)

// ProductSpec is one simulated product with the convention sets used by the
// two systems and the ground-truth set of differences recorded at build time.
type ProductSpec struct {
	ID         string
	Name       string
	KindMix    []engine.Kind // instrument kinds this product contains
	ConfigA    engine.Config
	ConfigB    engine.Config
	TrueCauses []recon.Cause // expected attributable causes (ground truth)
}

// Dataset is the generated simulation output.
type Dataset struct {
	Products    []ProductSpec
	Instruments []engine.Instrument
	Cal         *calendar.Calendar
}

// Products returns the 12 simulated product definitions. Products P00..P10
// carry exactly one or several known convention differences; P11 is the
// zero-difference control product (both systems identical).
func Products() []ProductSpec {
	base := func(name string, dc daycount.Convention) engine.Config {
		return engine.Config{
			Name: name, DayCount: dc, EOM: schedule.EOMClamp,
			PayBDC: calendar.BDCUnadjusted, AdjustAccrual: false, Rounding: money.RoundHalfUp,
		}
	}
	cfg := func(name string, dc daycount.Convention, eom schedule.EOMPolicy,
		bdc calendar.BusinessDayConvention, adj bool, r money.Rounding) engine.Config {
		return engine.Config{
			Name: name, DayCount: dc, EOM: eom, PayBDC: bdc,
			AdjustAccrual: adj, Rounding: r,
		}
	}

	return []ProductSpec{
		{
			ID: "P00", Name: "ACT360-vs-ACT365F 短期流贷", KindMix: []engine.Kind{engine.Loan},
			ConfigA:    base("funds", daycount.Act360),
			ConfigB:    base("core", daycount.Act365F),
			TrueCauses: []recon.Cause{recon.CauseDayCount},
		},
		{
			ID: "P01", Name: "30/360-vs-ACT365F 按揭", KindMix: []engine.Kind{engine.Loan},
			ConfigA:    cfg("funds", daycount.Thirty360, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{recon.CauseDayCount},
		},
		{
			ID: "P02", Name: "EOM口径分歧 月末放款", KindMix: []engine.Kind{engine.Loan},
			ConfigA:    cfg("funds", daycount.Act365F, schedule.EOMSticky, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{recon.CauseEOM},
		},
		{
			ID: "P03", Name: "付息日顺延分歧", KindMix: []engine.Kind{engine.Loan, engine.Bond},
			ConfigA:    cfg("funds", daycount.Act365F, schedule.EOMClamp, calendar.BDCFollowing, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCModifiedFollow, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{recon.CauseHoliday},
		},
		{
			ID: "P04", Name: "顺延是否计入计息天数", KindMix: []engine.Kind{engine.Loan, engine.Bond},
			ConfigA:    cfg("funds", daycount.Act365F, schedule.EOMClamp, calendar.BDCFollowing, true, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCFollowing, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{recon.CauseAdjustAccr},
		},
		{
			ID: "P05", Name: "舍入规则分歧", KindMix: []engine.Kind{engine.Loan},
			ConfigA:    cfg("funds", daycount.Act365F, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundTrunc),
			TrueCauses: []recon.Cause{recon.CauseRounding},
		},
		{
			ID: "P06", Name: "ACT/ACT 跨闰年债券", KindMix: []engine.Kind{engine.Bond},
			ConfigA:    cfg("funds", daycount.ActActISDA, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{recon.CauseDayCount},
		},
		{
			ID: "P07", Name: "30E/360 ISDA 月末规则", KindMix: []engine.Kind{engine.Bond},
			ConfigA:    cfg("funds", daycount.Thirty360EISDA, schedule.EOMLastDay30, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Thirty360E, schedule.EOMClamp, calendar.BDCUnadjusted, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{recon.CauseDayCount, recon.CauseEOM},
		},
		{
			ID: "P08", Name: "前置 vs 后置 付息", KindMix: []engine.Kind{engine.Loan, engine.Bond},
			ConfigA:    cfg("funds", daycount.Act365F, schedule.EOMClamp, calendar.BDCFollowing, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCPreceding, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{recon.CauseHoliday},
		},
		{
			ID: "P09", Name: "全口径分歧 综合产品A", KindMix: []engine.Kind{engine.Loan},
			ConfigA: cfg("funds", daycount.Act360, schedule.EOMSticky, calendar.BDCFollowing, true, money.RoundHalfUp),
			ConfigB: cfg("core", daycount.Thirty360, schedule.EOMClamp, calendar.BDCPreceding, false, money.RoundTrunc),
			TrueCauses: []recon.Cause{
				recon.CauseDayCount, recon.CauseEOM, recon.CauseHoliday,
				recon.CauseAdjustAccr, recon.CauseRounding,
			},
		},
		{
			ID: "P10", Name: "全口径分歧 综合产品B", KindMix: []engine.Kind{engine.Bond},
			ConfigA: cfg("funds", daycount.ActActISDA, schedule.EOMLastDay30, calendar.BDCModifiedFollow, true, money.RoundHalfEven),
			ConfigB: cfg("core", daycount.Act360, schedule.EOMSticky, calendar.BDCPreceding, false, money.RoundHalfUp),
			TrueCauses: []recon.Cause{
				recon.CauseDayCount, recon.CauseEOM, recon.CauseHoliday,
				recon.CauseAdjustAccr, recon.CauseRounding,
			},
		},
		{
			ID: "P11", Name: "对照组 两边口径完全一致", KindMix: []engine.Kind{engine.Loan, engine.Bond},
			ConfigA:    cfg("funds", daycount.Act365F, schedule.EOMClamp, calendar.BDCFollowing, false, money.RoundHalfUp),
			ConfigB:    cfg("core", daycount.Act365F, schedule.EOMClamp, calendar.BDCFollowing, false, money.RoundHalfUp),
			TrueCauses: nil,
		},
	}
}

// Generate builds n instruments. seed makes every run reproducible. Value
// dates are deliberately concentrated around month ends and holiday block
// edges; terms span several leap years (2016, 2020, 2024, 2028).
func Generate(n int, seed uint64) Dataset {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	prods := Products()
	cal := BuildCNCalendar(2015, 2030)

	instruments := make([]engine.Instrument, 0, n)
	controlShare := 0.10 // P11 gets ~10% of volume
	for i := 0; i < n; i++ {
		var p ProductSpec
		if rng.Float64() < controlShare {
			p = prods[11]
		} else {
			p = prods[rng.IntN(11)]
		}
		kind := p.KindMix[rng.IntN(len(p.KindMix))]

		valueDate := sampleValueDate(rng)
		termMonths := []int{3, 6, 12, 24, 36, 60}[rng.IntN(6)]
		maturity := dates.AddMonthClamped(valueDate, termMonths)

		freq := schedule.FrequencyMonths([]int{1, 3, 6, 12}[rng.IntN(4)])
		principalCents := int64(50_000_00) + rng.Int64N(9_950_000_00) // 50k..10m in cents
		rateBPS := int64(150 + rng.IntN(651))                         // 1.50%..8.00%

		instruments = append(instruments, engine.Instrument{
			ID:        fmt.Sprintf("INS-%06d", i+1),
			ProductID: p.ID,
			Kind:      kind,
			Principal: money.FromCents(principalCents),
			RateBPS:   rateBPS,
			ValueDate: valueDate,
			Maturity:  maturity,
			Frequency: freq,
		})
	}
	return Dataset{Products: prods, Instruments: instruments, Cal: cal}
}

func sampleValueDate(rng *rand.Rand) dates.Date {
	// 40% month-end window (25th..last day), 25% holiday-edge window,
	// 35% ordinary day. Years 2015..2026, so a 5-year term reaches 2031 and
	// crosses leap years 2016/2020/2024/2028.
	y := 2015 + rng.IntN(12)
	mt := time.Month(1 + rng.IntN(12))
	last := dates.LastDayOfMonth(y, mt).Day()

	var day int
	switch rng.IntN(10) {
	case 0, 1, 2, 3, 4: // month-end window (25th..last day), incl. the exact last day
		lo := last - 6
		if lo < 1 {
			lo = 1
		}
		day = lo + rng.IntN(last-lo+1)
	case 5, 6: // near a statutory holiday edge
		day = holidayEdgeDay(rng, y, int(mt), last)
	default:
		day = 1 + rng.IntN(last)
	}
	return dates.New(y, mt, day)
}

func holidayEdgeDay(rng *rand.Rand, y, m, last int) int {
	edges := map[int][]int{
		1:  {3, 4},
		2:  {6, 13},
		4:  {3, 7},
		5:  {5, 6},
		6:  {18, 22},
		9:  {14, 18},
		10: {7, 8, 9},
	}
	if cand, ok := edges[m]; ok {
		d := cand[rng.IntN(len(cand))]
		if d <= last {
			return d
		}
	}
	return 1 + rng.IntN(last)
}
