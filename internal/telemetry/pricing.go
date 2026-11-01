package telemetry

// tokensPerMillion is the unit of configured prices.
const tokensPerMillion = 1_000_000

// Price is the configured price of one model, in USD per million tokens.
type Price struct {
	InputPerMillion  float64 `json:"inputPerMillion" yaml:"input_per_million"`
	OutputPerMillion float64 `json:"outputPerMillion" yaml:"output_per_million"`
}

// Pricing maps a model name to its price.
type Pricing map[string]Price

// Cost returns the estimated cost in USD of a call (CA-OBS-01.3). It reports false, with a
// cost of 0, when the model has no configured price.
func (p Pricing) Cost(model string, inputTokens, outputTokens int64) (float64, bool) {
	price, ok := p[model]
	if !ok {
		return 0, false
	}
	// One division at the end keeps the result correctly rounded for integer prices.
	total := float64(inputTokens)*price.InputPerMillion + float64(outputTokens)*price.OutputPerMillion
	return total / tokensPerMillion, true
}
