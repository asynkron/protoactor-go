package selfterminate_test

import (
	"testing"

	"github.com/asynkron/protoactor-go/internal/analysis/selfterminate"
	"golang.org/x/tools/go/analysis/analysistest"
)

// TestAnalyzer checks both required reports and deliberately silent cases.
func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), selfterminate.Analyzer, "receivers", "lookalike")
}
