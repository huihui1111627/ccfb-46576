package daycount

import "math/big"

func rat(n, d int64) *big.Rat { return big.NewRat(n, d) }
