// Package web serves the reconciliation UI and JSON API from a single binary
// with all static assets embedded.
package web

import (
	"encoding/json"
	"net/http"
	"sort"

	"interestrecon/internal/dates"
	"interestrecon/internal/engine"
	"interestrecon/internal/money"
	"interestrecon/internal/recon"
	"interestrecon/internal/report"
	"interestrecon/internal/sim"
)

// Server holds the precomputed dataset and reconciliation results.
type Server struct {
	ds        sim.Dataset
	portfolio *report.Portfolio
	instrIdx  map[string]engine.Instrument
	prodIdx   map[string]sim.ProductSpec
	diffs     map[string]recon.InstrumentDiff
	resultsA  map[string]engine.Result
	resultsB  map[string]engine.Result
	mux       *http.ServeMux
}

// NewServer precomputes everything once at startup.
func NewServer(ds sim.Dataset, pf *report.Portfolio) *Server {
	s := &Server{
		ds:        ds,
		portfolio: pf,
		instrIdx:  map[string]engine.Instrument{},
		prodIdx:   map[string]sim.ProductSpec{},
		diffs:     map[string]recon.InstrumentDiff{},
		resultsA:  map[string]engine.Result{},
		resultsB:  map[string]engine.Result{},
	}
	for _, p := range ds.Products {
		s.prodIdx[p.ID] = p
	}
	for _, in := range ds.Instruments {
		s.instrIdx[in.ID] = in
		p := s.prodIdx[in.ProductID]
		s.resultsA[in.ID] = engine.Calculate(in, p.ConfigA, ds.Cal)
		s.resultsB[in.ID] = engine.Calculate(in, p.ConfigB, ds.Cal)
		s.diffs[in.ID] = recon.Compare(in, p.ConfigA, p.ConfigB, ds.Cal)
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/summary", s.handleSummary)
	mux.HandleFunc("GET /api/products", s.handleProducts)
	mux.HandleFunc("GET /api/causes", s.handleCauses)
	mux.HandleFunc("GET /api/instruments", s.handleInstruments)
	mux.HandleFunc("GET /api/instrument/{id}", s.handleInstrument)
	mux.HandleFunc("GET /api/instrument/{id}/calendar", s.handleCalendar)
	mux.HandleFunc("GET /api/holidays", s.handleHolidays)
	mux.Handle("/", http.FileServer(http.FS(staticFS)))
	s.mux = mux
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.mux }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// ---- DTOs -----------------------------------------------------------------

type summaryDTO struct {
	TotalInstruments      int               `json:"totalInstruments"`
	DiffInstruments       int               `json:"diffInstruments"`
	ControlTotal          int               `json:"controlTotal"`
	ControlDiff           int               `json:"controlDiff"`
	GroundTruthErrors     []string          `json:"groundTruthErrors"`
	Act365UniformDayCount counterfactualDTO `json:"act365UniformDayCount"`
	Act365FullStandard    counterfactualDTO `json:"act365FullStandard"`
	StandardConfig        configDTO         `json:"standardConfig"`
}

type counterfactualDTO struct {
	Label           string `json:"label"`
	DiffInstruments int    `json:"diffInstruments"`
	TotalAbsDelta   string `json:"totalAbsDelta"`
}

type configDTO struct {
	Name          string `json:"name"`
	DayCount      string `json:"dayCount"`
	EOM           string `json:"eom"`
	PayBDC        string `json:"payBDC"`
	AdjustAccrual bool   `json:"adjustAccrual"`
	Rounding      string `json:"rounding"`
}

func toConfigDTO(c engine.Config) configDTO {
	return configDTO{
		Name: c.Name, DayCount: string(c.DayCount), EOM: string(c.EOM),
		PayBDC: string(c.PayBDC), AdjustAccrual: c.AdjustAccrual, Rounding: c.Rounding.String(),
	}
}

type causeDTO struct {
	Cause        string `json:"cause"`
	Instruments  int    `json:"instruments"`
	PeriodHits   int    `json:"periodHits"`
	AbsAmount    string `json:"absAmount"`
	SignedAmount string `json:"signedAmount"`
}

type productDTO struct {
	ProductID      string              `json:"productId"`
	ProductName    string              `json:"productName"`
	Count          int                 `json:"count"`
	DiffCount      int                 `json:"diffCount"`
	Control        bool                `json:"control"`
	TotalAbsDiff   string              `json:"totalAbsDiff"`
	TrueCauses     []string            `json:"trueCauses"`
	MissingCauses  []string            `json:"missingCauses"`
	SpuriousCauses []string            `json:"spuriousCauses"`
	ConfigA        configDTO           `json:"configA"`
	ConfigB        configDTO           `json:"configB"`
	Recommendation configDTO           `json:"recommendation"`
	CauseStats     map[string]causeDTO `json:"causeStats"`
}

type instrumentRowDTO struct {
	ID        string   `json:"id"`
	ProductID string   `json:"productId"`
	Kind      string   `json:"kind"`
	ValueDate string   `json:"valueDate"`
	Maturity  string   `json:"maturity"`
	Frequency int      `json:"frequency"`
	Principal string   `json:"principal"`
	RateBPS   int64    `json:"rateBps"`
	TotalA    string   `json:"totalA"`
	TotalB    string   `json:"totalB"`
	Delta     string   `json:"delta"`
	Causes    []string `json:"causes"`
	Periods   int      `json:"periods"`
}

type periodDTO struct {
	Index            int               `json:"index"`
	UnadjStart       string            `json:"unadjStart"`
	UnadjEnd         string            `json:"unadjEnd"`
	AccrualStart     string            `json:"accrualStart"`
	AccrualEnd       string            `json:"accrualEnd"`
	PayDate          string            `json:"payDate"`
	DayCount         int               `json:"dayCount"`
	BookedInterest   string            `json:"bookedInterest"`
	StageDeltas      map[string]string `json:"stageDeltas,omitempty"`
	PayDateMoved     bool              `json:"payDateMoved,omitempty"`
	AccrualDatesDiff bool              `json:"accrualDatesDiff,omitempty"`
	UnadjDatesDiff   bool              `json:"unadjDatesDiff,omitempty"`
}

type instrumentDetailDTO struct {
	Instrument  instrumentRowDTO  `json:"instrument"`
	Product     productDTO        `json:"product"`
	ConfigA     configDTO         `json:"configA"`
	ConfigB     configDTO         `json:"configB"`
	PeriodsA    []periodDTO       `json:"periodsA"`
	PeriodsB    []periodDTO       `json:"periodsB"`
	Diff        instrumentDiffDTO `json:"diff"`
	ReferenceOK bool              `json:"referenceOk"`
}

type instrumentDiffDTO struct {
	TotalA        string            `json:"totalA"`
	TotalB        string            `json:"totalB"`
	TotalDelta    string            `json:"totalDelta"`
	CauseCents    map[string]string `json:"causeCents"`
	CausesPresent []string          `json:"causesPresent"`
	Periods       []periodDiffDTO   `json:"periods"`
}

type periodDiffDTO struct {
	Index            int               `json:"index"`
	ADays            int               `json:"aDays"`
	BDays            int               `json:"bDays"`
	ABooked          string            `json:"aBooked"`
	BBooked          string            `json:"bBooked"`
	TotalDelta       string            `json:"totalDelta"`
	StageDeltas      map[string]string `json:"stageDeltas"`
	PayDateMoved     bool              `json:"payDateMoved"`
	AccrualDatesDiff bool              `json:"accrualDatesDiff"`
	UnadjDatesDiff   bool              `json:"unadjDatesDiff"`
	APayDate         string            `json:"aPayDate"`
	BPayDate         string            `json:"bPayDate"`
}

type calendarDayDTO struct {
	Date        string `json:"date"`
	Weekday     string `json:"weekday"`
	BusinessDay bool   `json:"businessDay"`
	Holiday     bool   `json:"holiday"`
	WeightA     string `json:"weightA,omitempty"`
	WeightB     string `json:"weightB,omitempty"`
	Side        string `json:"side,omitempty"` // A / B / BOTH period-boundary marker
}

// ---- Handlers -------------------------------------------------------------

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	pf := s.portfolio
	writeJSON(w, summaryDTO{
		TotalInstruments:  pf.TotalInstruments,
		DiffInstruments:   pf.DiffInstruments,
		ControlTotal:      pf.ControlTotal,
		ControlDiff:       pf.ControlDiff,
		GroundTruthErrors: pf.GroundTruthErrors,
		Act365UniformDayCount: counterfactualDTO{
			Label:           pf.Act365UniformDayCount.Label,
			DiffInstruments: pf.Act365UniformDayCount.DiffInstruments,
			TotalAbsDelta:   money.FormatCents(pf.Act365UniformDayCount.TotalAbsDelta),
		},
		Act365FullStandard: counterfactualDTO{
			Label:           pf.Act365FullStandard.Label,
			DiffInstruments: pf.Act365FullStandard.DiffInstruments,
			TotalAbsDelta:   money.FormatCents(pf.Act365FullStandard.TotalAbsDelta),
		},
		StandardConfig: toConfigDTO(pf.StandardConfig),
	})
}

func (s *Server) handleCauses(w http.ResponseWriter, r *http.Request) {
	out := make([]causeDTO, 0, len(recon.AllCauses()))
	for _, c := range recon.AllCauses() {
		st := s.portfolio.CauseStats[c]
		out = append(out, causeDTO{
			Cause: string(c), Instruments: st.Instruments, PeriodHits: st.PeriodHits,
			AbsAmount: money.FormatCents(st.AbsCents), SignedAmount: money.FormatCents(st.SignedCents),
		})
	}
	writeJSON(w, out)
}

func (s *Server) handleProducts(w http.ResponseWriter, r *http.Request) {
	out := make([]productDTO, 0, len(s.portfolio.Products))
	for _, p := range s.portfolio.Products {
		spec := s.prodIdx[p.ProductID]
		dto := productDTO{
			ProductID: p.ProductID, ProductName: p.ProductName, Count: p.Count,
			DiffCount: p.DiffCount, Control: p.Control,
			TotalAbsDiff:   money.FormatCents(p.TotalAbsDiff),
			TrueCauses:     causesToStrings(p.TrueCauses),
			MissingCauses:  causesToStrings(p.MissingCauses),
			SpuriousCauses: causesToStrings(p.SpuriousCauses),
			ConfigA:        toConfigDTO(spec.ConfigA), ConfigB: toConfigDTO(spec.ConfigB),
			Recommendation: toConfigDTO(p.Recommendation),
			CauseStats:     map[string]causeDTO{},
		}
		for _, c := range recon.AllCauses() {
			cs := p.Causes[c]
			dto.CauseStats[string(c)] = causeDTO{
				Cause: string(c), Instruments: cs.Instruments, PeriodHits: cs.PeriodHits,
				AbsAmount: money.FormatCents(cs.AbsCents), SignedAmount: money.FormatCents(cs.SignedCents),
			}
		}
		out = append(out, dto)
	}
	writeJSON(w, out)
}

func causesToStrings(cs []recon.Cause) []string {
	if len(cs) == 0 {
		return []string{}
	}
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = string(c)
	}
	return out
}

func (s *Server) handleInstruments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	productID := q.Get("product")
	onlyDiff := q.Get("diffOnly") == "1"
	limit := 500
	rows := make([]instrumentRowDTO, 0, limit)
	// Stable ID order for deterministic pagination.
	ids := make([]string, 0, len(s.ds.Instruments))
	for _, in := range s.ds.Instruments {
		if productID != "" && in.ProductID != productID {
			continue
		}
		diff := s.diffs[in.ID]
		if onlyDiff && diff.TotalDelta == 0 && len(diff.CausesPresent) == 0 {
			continue
		}
		ids = append(ids, in.ID)
	}
	sort.Strings(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	for _, id := range ids {
		in := s.instrIdx[id]
		diff := s.diffs[id]
		causes := make([]string, 0, len(diff.CausesPresent))
		for _, c := range recon.AllCauses() {
			if diff.CausesPresent[c] {
				causes = append(causes, string(c))
			}
		}
		rows = append(rows, instrumentRowDTO{
			ID: in.ID, ProductID: in.ProductID, Kind: string(in.Kind),
			ValueDate: dates.Format(in.ValueDate), Maturity: dates.Format(in.Maturity),
			Frequency: int(in.Frequency), Principal: money.FormatCents(in.Principal.Cents()),
			RateBPS: in.RateBPS,
			TotalA:  money.FormatCents(diff.TotalACents), TotalB: money.FormatCents(diff.TotalBCents),
			Delta: money.FormatCents(diff.TotalDelta), Causes: causes,
			Periods: len(s.resultsA[in.ID].Periods),
		})
	}
	writeJSON(w, rows)
}

func (s *Server) handleInstrument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	in, ok := s.instrIdx[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	spec := s.prodIdx[in.ProductID]
	resA, resB := s.resultsA[id], s.resultsB[id]
	diff := s.diffs[id]
	refErr := engine.CheckAll(in, resA) == nil && engine.CheckAll(in, resB) == nil

	detail := instrumentDetailDTO{
		Instrument: instrumentRowDTO{
			ID: in.ID, ProductID: in.ProductID, Kind: string(in.Kind),
			ValueDate: dates.Format(in.ValueDate), Maturity: dates.Format(in.Maturity),
			Frequency: int(in.Frequency), Principal: money.FormatCents(in.Principal.Cents()),
			RateBPS: in.RateBPS, TotalA: money.FormatCents(diff.TotalACents),
			TotalB: money.FormatCents(diff.TotalBCents), Delta: money.FormatCents(diff.TotalDelta),
			Periods: len(resA.Periods),
		},
		Product: s.productDTO(spec.ID),
		ConfigA: toConfigDTO(spec.ConfigA), ConfigB: toConfigDTO(spec.ConfigB),
		PeriodsA: s.periods(resA, nil), PeriodsB: s.periods(resB, nil),
		Diff:        s.diffDTO(diff),
		ReferenceOK: refErr,
	}
	writeJSON(w, detail)
}

func (s *Server) productDTO(id string) productDTO {
	for _, p := range s.portfolio.Products {
		if p.ProductID == id {
			spec := s.prodIdx[id]
			return productDTO{
				ProductID: p.ProductID, ProductName: p.ProductName, Control: p.Control,
				TrueCauses:     causesToStrings(p.TrueCauses),
				Recommendation: toConfigDTO(p.Recommendation),
				ConfigA:        toConfigDTO(spec.ConfigA), ConfigB: toConfigDTO(spec.ConfigB),
			}
		}
	}
	return productDTO{}
}

func (s *Server) periods(res engine.Result, _ map[int]map[string]string) []periodDTO {
	out := make([]periodDTO, len(res.Periods))
	for i, p := range res.Periods {
		out[i] = periodDTO{
			Index: p.Index, UnadjStart: dates.Format(p.UnadjStart), UnadjEnd: dates.Format(p.UnadjEnd),
			AccrualStart: dates.Format(p.AccrualStart), AccrualEnd: dates.Format(p.AccrualEnd),
			PayDate: dates.Format(p.PayDate), DayCount: p.DayCount,
			BookedInterest: money.FormatCents(p.BookedCents),
		}
	}
	return out
}

func (s *Server) diffDTO(d recon.InstrumentDiff) instrumentDiffDTO {
	out := instrumentDiffDTO{
		TotalA: money.FormatCents(d.TotalACents), TotalB: money.FormatCents(d.TotalBCents),
		TotalDelta: money.FormatCents(d.TotalDelta),
		CauseCents: map[string]string{}, CausesPresent: []string{},
		Periods: make([]periodDiffDTO, len(d.Periods)),
	}
	for _, c := range recon.AllCauses() {
		out.CauseCents[string(c)] = money.FormatCents(d.CauseCents[c])
		if d.CausesPresent[c] {
			out.CausesPresent = append(out.CausesPresent, string(c))
		}
	}
	for i, p := range d.Periods {
		sd := map[string]string{}
		for _, c := range recon.AllCauses() {
			sd[string(c)] = money.FormatCents(p.StageDeltaCents[c])
		}
		out.Periods[i] = periodDiffDTO{
			Index: p.Index, ADays: p.ADays, BDays: p.BDays,
			ABooked: money.FormatCents(p.ABookedCents), BBooked: money.FormatCents(p.BBookedCents),
			TotalDelta: money.FormatCents(p.TotalDeltaCents), StageDeltas: sd,
			PayDateMoved: p.PayDateMoved, AccrualDatesDiff: p.AccrualDatesDiff,
			UnadjDatesDiff: p.UnadjDatesDiff,
			APayDate:       dates.Format(p.APayDate), BPayDate: dates.Format(p.BPayDate),
		}
	}
	return out
}

// handleCalendar renders the day-by-day accrual calendar for one instrument,
// merging both systems' periods and the reference daily weights.
func (s *Server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	in, ok := s.instrIdx[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	spec := s.prodIdx[in.ProductID]
	resA, resB := s.resultsA[id], s.resultsB[id]

	boundaryA := map[int]string{}
	boundaryB := map[int]string{}
	mark := func(res engine.Result, m map[int]string) {
		for _, p := range res.Periods {
			m[dates.Key(p.AccrualStart)] = "START"
			m[dates.Key(p.AccrualEnd)] = "END"
			m[dates.Key(p.PayDate)] = "PAY"
		}
	}
	mark(resA, boundaryA)
	mark(resB, boundaryB)

	// One representative period per system for the daily-weight walk: the
	// first period (the UI lets the user pick another via the period table).
	periodIdx := 0
	rows := []calendarDayDTO{}
	if len(resA.Periods) > 0 {
		pa, pb := resA.Periods[periodIdx], resB.Periods[periodIdx]
		start, end := pa.AccrualStart, pa.AccrualEnd
		if dates.Key(pb.AccrualStart) < dates.Key(start) {
			start = pb.AccrualStart
		}
		if dates.Key(pb.AccrualEnd) > dates.Key(end) {
			end = pb.AccrualEnd
		}
		walkerA := spec.ConfigA.DayCount.NewWalker(pa.AccrualStart)
		walkerB := spec.ConfigB.DayCount.NewWalker(pb.AccrualStart)
		for d := start; d.Before(end); d = dates.AddDays(d, 1) {
			row := calendarDayDTO{
				Date: dates.Format(d), Weekday: d.Weekday().String(),
				BusinessDay: s.ds.Cal.IsBusinessDay(d), Holiday: s.ds.Cal.IsHoliday(d),
			}
			if !d.Before(pa.AccrualStart) && d.Before(pa.AccrualEnd) {
				nA, dA := walkerA.StepFraction(dates.AddDays(d, 1))
				row.WeightA = formatFraction(nA, dA)
			}
			if !d.Before(pb.AccrualStart) && d.Before(pb.AccrualEnd) {
				nB, dB := walkerB.StepFraction(dates.AddDays(d, 1))
				row.WeightB = formatFraction(nB, dB)
			}
			_, inA := boundaryA[dates.Key(d)]
			_, inB := boundaryB[dates.Key(d)]
			switch {
			case inA && inB:
				row.Side = "BOTH"
			case inA:
				row.Side = "A"
			case inB:
				row.Side = "B"
			}
			rows = append(rows, row)
		}
	}
	writeJSON(w, map[string]any{
		"instrumentId": id, "periodIndex": periodIdx + 1, "days": rows,
		"convA": string(spec.ConfigA.DayCount), "convB": string(spec.ConfigB.DayCount),
	})
}

func formatFraction(n, d int) string {
	if n == 0 {
		return "0"
	}
	return itoa(n) + "/" + itoa(d)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func (s *Server) handleHolidays(w http.ResponseWriter, r *http.Request) {
	type holidayDTO struct {
		Date    string `json:"date"`
		Weekday string `json:"weekday"`
	}
	hs := s.ds.Cal.Holidays()
	out := make([]holidayDTO, 0, len(hs))
	for _, d := range hs {
		out = append(out, holidayDTO{Date: dates.Format(d), Weekday: d.Weekday().String()})
	}
	writeJSON(w, out)
}

