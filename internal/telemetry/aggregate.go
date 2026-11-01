package telemetry

import "time"

// CostReportFormatVersion is the format version of CostReport.
const CostReportFormatVersion = 1

// dayLayout is the UTC day key of CostReport.ByDay.
const dayLayout = "2006-01-02"

// DayKey returns the UTC day of t as used in CostReport.ByDay (YYYY-MM-DD).
func DayKey(t time.Time) string {
	return t.UTC().Format(dayLayout)
}

// Add accumulates one record into the totals.
func (t Totals) Add(rec UsageRecord) Totals {
	t.Calls++
	t.InputTokens += rec.InputTokens
	t.OutputTokens += rec.OutputTokens
	t.CostUSD += rec.CostUSD
	return t
}

// Aggregate builds the cost report with totals overall, by stage, by client session and by
// UTC day (CA-OBS-02.1). Records without stage or session only count in the groups they have.
// It is a pure function: the maps are never nil, so the report always validates.
func Aggregate(records []UsageRecord) CostReport {
	report := CostReport{
		FormatVersion: CostReportFormatVersion,
		ByStage:       map[string]Totals{},
		BySession:     map[string]Totals{},
		ByDay:         map[string]Totals{},
	}
	for _, rec := range records {
		report.Total = report.Total.Add(rec)
		addTo(report.ByStage, rec.Stage, rec)
		addTo(report.BySession, rec.Session, rec)
		addTo(report.ByDay, DayKey(rec.Time), rec)
	}
	return report
}

func addTo(group map[string]Totals, key string, rec UsageRecord) {
	if key == "" {
		return
	}
	group[key] = group[key].Add(rec)
}
