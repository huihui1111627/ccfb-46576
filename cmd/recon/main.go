// Command interestrecon generates the simulated two-system portfolio, runs
// the full reconciliation with ground-truth validation, and prints a report.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"interestrecon/internal/dates"
	"interestrecon/internal/engine"
	"interestrecon/internal/money"
	"interestrecon/internal/recon"
	"interestrecon/internal/report"
	"interestrecon/internal/sim"
)

func main() {
	n := flag.Int("n", 30000, "number of instruments to generate")
	seed := flag.Uint64("seed", 20261202, "deterministic RNG seed")
	flag.Parse()

	fmt.Printf("生成仿真数据: %d 笔贷款/债券 (seed=%d)...\n", *n, *seed)
	t0 := time.Now()
	ds := sim.Generate(*n, *seed)
	fmt.Printf("  产品 %d 个, 节假日 %d 天, 耗时 %s\n",
		len(ds.Products), len(ds.Cal.Holidays()), time.Since(t0).Round(time.Millisecond))

	// Reference-alignment gate across the whole portfolio.
	t0 = time.Now()
	prodByID := map[string]sim.ProductSpec{}
	for _, p := range ds.Products {
		prodByID[p.ID] = p
	}
	var refFailures int
	for _, in := range ds.Instruments {
		p := prodByID[in.ProductID]
		if err := engine.CheckAll(in, engine.Calculate(in, p.ConfigA, ds.Cal)); err != nil {
			refFailures++
		}
		if err := engine.CheckAll(in, engine.Calculate(in, p.ConfigB, ds.Cal)); err != nil {
			refFailures++
		}
	}
	fmt.Printf("逐笔按日参考算法校验: %d 个计息结果, 失败 %d, 耗时 %s\n",
		(*n)*2, refFailures, time.Since(t0).Round(time.Millisecond))
	if refFailures > 0 {
		fmt.Fprintln(os.Stderr, "参考算法校验未通过，终止")
		os.Exit(1)
	}

	t0 = time.Now()
	pf := report.Run(ds)
	fmt.Printf("对账归因: 耗时 %s\n\n", time.Since(t0).Round(time.Millisecond))

	printPortfolio(pf)
}

func printPortfolio(pf *report.Portfolio) {
	fmt.Println("================ 组合级总览 ================")
	fmt.Printf("总笔数 %d | 有差异 %d (%.2f%%) | 对照组 %d 笔, 对照组差异 %d 笔\n",
		pf.TotalInstruments, pf.DiffInstruments,
		100*float64(pf.DiffInstruments)/float64(pf.TotalInstruments),
		pf.ControlTotal, pf.ControlDiff)
	if len(pf.GroundTruthErrors) > 0 {
		fmt.Printf("!! 归因与真实口径不符: %d 笔, 首笔: %s\n",
			len(pf.GroundTruthErrors), pf.GroundTruthErrors[0])
	} else {
		fmt.Println("归因真实性校验: 全部归因与造数登记口径一致，无误报")
	}

	fmt.Println("\n---------------- 差异来源分布 ----------------")
	for _, c := range recon.AllCauses() {
		s := pf.CauseStats[c]
		fmt.Printf("%-18s 涉及 %6d 笔 | 期间命中 %6d | 归因金额(绝对值) %14s 元 | 净额 %14s 元\n",
			string(c), s.Instruments, s.PeriodHits,
			money.FormatCents(s.AbsCents), money.FormatCents(s.SignedCents))
	}

	fmt.Println("\n---------------- 按产品汇总 ----------------")
	for _, p := range pf.Products {
		marker := "  "
		if p.Control {
			marker = "对"
		}
		fmt.Printf("%s %s %-28s %5d 笔, 差异 %5d 笔, 绝对差额 %12s 元\n",
			marker, p.ProductID, p.ProductName, p.Count, p.DiffCount,
			money.FormatCents(p.TotalAbsDiff))
		if len(p.MissingCauses) > 0 || len(p.SpuriousCauses) > 0 {
			fmt.Printf("     !! 漏归因 %v 误归因 %v\n", p.MissingCauses, p.SpuriousCauses)
		}
		r := p.Recommendation
		fmt.Printf("     建议统一: %s / %s / %s / 调整计入计息=%v / %s\n",
			r.DayCount, r.EOM, r.PayBDC, r.AdjustAccrual, r.Rounding)
	}

	fmt.Println("\n---------------- 与简单 ACT/365F 做法对比 ----------------")
	cf1 := pf.Act365UniformDayCount
	fmt.Printf("仅把天数惯例两边统一为 ACT/365F: 差异笔数 %d (原 %d), 残余绝对差额 %s 元\n",
		cf1.DiffInstruments, pf.DiffInstruments, money.FormatCents(cf1.TotalAbsDelta))
	cf2 := pf.Act365FullStandard
	fmt.Printf("两边统一为完整标准口径:           差异笔数 %d, 残余绝对差额 %s 元\n",
		cf2.DiffInstruments, money.FormatCents(cf2.TotalAbsDelta))

	// Date sanity for the hardest edge cases.
	fmt.Println("\n---------------- 边界日期自检 ----------------")
	for _, s := range []string{"2020-02-29", "2024-02-29", "2028-02-29", "2024-10-09", "2024-10-10"} {
		d := dates.MustParse(s)
		fmt.Printf("%s (%s)\n", s, d.Weekday())
	}
}
