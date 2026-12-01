package w32

import (
	"fmt"
	"strconv"
)

func sprintf(f string, a ...any) string { return fmt.Sprintf(f, a...) }
func itoa(v uint32) string              { return strconv.FormatUint(uint64(v), 10) }
