package serial

import "testing"

// The pedal table maps position to volume percent; it must never go
// backwards as the pedal moves.
func TestExpressionPercentageMonotonic(t *testing.T) {
	prev := expressionPercentage(0)
	for value := 98; value <= 32293; value += 97 {
		cur := expressionPercentage(value)
		if cur < prev {
			t.Fatalf("table not monotonic at %d: %d%% after %d%%", value, cur, prev)
		}
		prev = cur
	}
}
