// Package demo reports whether this instance runs as a public demo (DEMO_MODE=true).
package demo

import (
	"os"
	"strconv"
)

func Enabled() bool {
	on, _ := strconv.ParseBool(os.Getenv("DEMO_MODE"))
	return on
}
