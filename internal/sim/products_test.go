package sim

import (
	"testing"

	"interestrecon/internal/recon"
)

// Every product's recorded ground truth must match the settings that actually
// differ between its two system configs, and the control product must be
// truly identical.
func TestProductGroundTruthConsistency(t *testing.T) {
	for _, p := range Products() {
		truth := map[recon.Cause]bool{}
		for _, c := range p.TrueCauses {
			truth[c] = true
		}
		if p.ConfigA.DayCount != p.ConfigB.DayCount && !truth[recon.CauseDayCount] {
			t.Errorf("%s: day count differs but DAY_COUNT not in true causes", p.ID)
		}
		if p.ConfigA.EOM != p.ConfigB.EOM && !truth[recon.CauseEOM] {
			t.Errorf("%s: EOM differs but EOM_POLICY not in true causes", p.ID)
		}
		if p.ConfigA.PayBDC != p.ConfigB.PayBDC && !truth[recon.CauseHoliday] {
			t.Errorf("%s: BDC differs but HOLIDAY_ADJ not in true causes", p.ID)
		}
		if p.ConfigA.AdjustAccrual != p.ConfigB.AdjustAccrual && !truth[recon.CauseAdjustAccr] {
			t.Errorf("%s: accrual flag differs but ADJUSTED_ACCRUAL not in true causes", p.ID)
		}
		if p.ConfigA.Rounding != p.ConfigB.Rounding && !truth[recon.CauseRounding] {
			t.Errorf("%s: rounding differs but ROUNDING not in true causes", p.ID)
		}
		if len(p.TrueCauses) == 0 {
			a, b := p.ConfigA, p.ConfigB
			a.Name, b.Name = "", ""
			if a != b {
				t.Errorf("%s: control product configs differ", p.ID)
			}
		}
	}
}
