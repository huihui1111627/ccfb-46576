// Command webserver builds the simulated portfolio, reconciles it, and serves
// the single-binary web UI with embedded static assets.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"interestrecon/internal/report"
	"interestrecon/internal/sim"
	"interestrecon/internal/web"
)

func main() {
	n := flag.Int("n", 30000, "number of instruments")
	seed := flag.Uint64("seed", 20261202, "RNG seed")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	fmt.Printf("构建仿真组合: %d 笔...\n", *n)
	ds := sim.Generate(*n, *seed)
	pf := report.Run(ds)
	fmt.Printf("差异笔数 %d/%d, 对照组差异 %d, 归因误报 %d\n",
		pf.DiffInstruments, pf.TotalInstruments, pf.ControlDiff, len(pf.GroundTruthErrors))

	srv := web.NewServer(ds, pf)
	fmt.Printf("计息对账台已启动: http://localhost%s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
