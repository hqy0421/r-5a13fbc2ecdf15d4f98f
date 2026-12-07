package report_test

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"

	"relayclock/internal/domain"
	"relayclock/internal/exchange"
	"relayclock/internal/report"
)

func tickedReview(t *testing.T) report.Review {
	t.Helper()
	trial := domain.Trial{
		ID: "ticked",
		Sources: []domain.Source{
			{ID: "deck", Kind: domain.Timer, RawRadius: 2},
			{ID: "pad", Kind: domain.Pad},
			{ID: "cam", Kind: domain.Video, RawRadius: 1},
		},
		Lanes: []domain.Lane{{ID: "L1", Windows: []domain.Window{{From: 45000, To: 46000}, {From: 75000, To: 76000}}}},
		Marks: []domain.Mark{
			{ID: "pad-near", Source: "pad", Raw: 1000, Ref: domain.Bounds{Lo: 998, Hi: 1002}, Tick: 100, TickMode: domain.TickTruncate},
			{ID: "pad-far", Source: "pad", Raw: 71000, Ref: domain.Bounds{Lo: 70998, Hi: 71002}, Tick: 100, TickMode: domain.TickTruncate},
			{ID: "cam-near", Source: "cam", Raw: 0, Ref: domain.Bounds{Lo: 0, Hi: 0}},
			{ID: "cam-far", Source: "cam", Raw: 2000, Ref: domain.Bounds{Lo: 80000, Hi: 80000}},
		},
		Signals: []domain.Signal{
			{ID: "horn", Source: "deck", Kind: domain.Start, Raw: 15200, Tick: 100, TickMode: domain.TickTruncate},
			{ID: "touch1", Source: "pad", Lane: "L1", Kind: domain.Touch, Raw: 45500},
			{ID: "leave1", Source: "cam", Lane: "L1", Kind: domain.Leave, Raw: 1140},
			{ID: "touch2", Source: "pad", Lane: "L1", Kind: domain.Touch, Raw: 75500},
		},
	}
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	return report.Assemble(exchange.Build(trial))
}

func TestSplitsCSVSeparatesTickAndRadius(t *testing.T) {
	review := tickedReview(t)
	var buf bytes.Buffer
	if err := report.WriteCSV(&buf, review); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	header := rows[0]
	if got := strings.Join(header[len(header)-4:], ","); got != "from_display_tick_ms,from_device_radius,to_display_tick_ms,to_device_radius" {
		t.Fatalf("provenance columns missing: %v", header)
	}
	var swim, exchange []string
	for _, row := range rows[1:] {
		switch {
		case row[4] == "swim" && row[9] == "horn":
			swim = row
		case row[4] == "exchange":
			exchange = row
		}
	}
	if swim == nil || exchange == nil {
		t.Fatalf("expected a first-leg swim and an exchange row: %v", rows)
	}
	if swim[12] != "100" || swim[13] != "2" {
		t.Fatalf("start endpoint must show its own tick and the timer radius: %v", swim)
	}
	if swim[11] != "touch1" || swim[14] != "100" || swim[15] != "0" {
		t.Fatalf("pad endpoint must show the mark tick and the pad radius: %v", swim)
	}
	if exchange[14] != "" || exchange[15] != "1" {
		t.Fatalf("camera endpoint has no display tick, only its frame radius: %v", exchange)
	}
}

func TestSplitsCSVLeavesUnresolvedEndpointsBlank(t *testing.T) {
	trial := domain.Trial{
		ID:      "empty",
		Sources: []domain.Source{{ID: "deck", Kind: domain.Timer}},
		Lanes:   []domain.Lane{{ID: "L1", Windows: []domain.Window{{From: 10, To: 20}}}},
		Signals: []domain.Signal{{ID: "horn", Source: "deck", Kind: domain.Start, Raw: 1}},
	}
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	review := report.Assemble(exchange.Build(trial))
	var buf bytes.Buffer
	if err := report.WriteCSV(&buf, review); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("unexpected rows: %v %v", rows, err)
	}
	row := rows[1]
	if row[12] != "" || row[13] != "0" || row[14] != "" || row[15] != "" {
		t.Fatalf("missing endpoints carry no provenance: %v", row)
	}
}
