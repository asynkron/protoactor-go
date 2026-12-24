// Command protoactor-analyzer checks Receive methods for synchronous waits on
// their own actor's termination. It is an opt-in prototype, separate from lint.
package main

import (
	"github.com/asynkron/protoactor-go/internal/analysis/selfterminate"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(selfterminate.Analyzer)
}
