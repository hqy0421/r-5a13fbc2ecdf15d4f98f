package exchange_test

import (
	"testing"

	"relayclock/internal/clock"
	"relayclock/internal/domain"
	"relayclock/internal/exchange"
	"relayclock/internal/report"
)

func TestSharedStartKeepsOneReadingAndTick(t *testing.T) {
	trial := domain.Trial{
		ID: "shared-start",
		Sources: []domain.Source{
			{ID: "deck", Kind: domain.Timer, RawRadius: 2},
			{ID: "pad", Kind: domain.Pad},
		},
		Lanes: []domain.Lane{
			{ID: "L4", Windows: []domain.Window{{From: 45000, To: 46000}}},
			{ID: "L5", Windows: []domain.Window{{From: 45000, To: 46000}}},
		},
		Marks: []domain.Mark{
			{ID: "near", Source: "pad", Raw: 1000, Ref: domain.Bounds{Lo: 998, Hi: 1002}},
			{ID: "far", Source: "pad", Raw: 71000, Ref: domain.Bounds{Lo: 70998, Hi: 71002}},
		},
		Signals: []domain.Signal{
			{ID: "horn", Source: "deck", Kind: domain.Start, Raw: 15200, Tick: 100, TickMode: domain.TickTruncate},
			{ID: "l4-touch", Source: "pad", Lane: "L4", Kind: domain.Touch, Raw: 45500},
			{ID: "l5-touch", Source: "pad", Lane: "L5", Kind: domain.Touch, Raw: 45510},
		},
	}
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	r := report.Assemble(exchange.Build(trial))
	if r.Replay.Start.Status != "observed" || r.Replay.Start.Signal != "horn" {
		t.Fatalf("start pick: %#v", r.Replay.Start)
	}
	var start *clock.Observation
	for i, o := range r.Replay.Observations {
		if o.Signal.ID == "horn" {
			start = &r.Replay.Observations[i]
		}
	}
	if start == nil || start.Time == nil || *start.Time != (domain.Bounds{Lo: 15198, Hi: 15301}) ||
		start.Signal.Tick != 100 || start.Signal.TickMode != domain.TickTruncate {
		t.Fatalf("start observation must keep the declared tick: %#v", start)
	}
	if len(r.Splits) != 2 {
		t.Fatalf("expected one swim per lane: %#v", r.Splits)
	}
	for _, split := range r.Splits {
		if split.Swim.From.Signal != "horn" {
			t.Fatalf("lane %s must reference the shared start reading: %#v", split.Lane, split.Swim.From)
		}
	}
	if *r.Splits[0].Swim.Time != (domain.Bounds{Lo: 30197, Hi: 30304}) ||
		*r.Splits[1].Swim.Time != (domain.Bounds{Lo: 30207, Hi: 30314}) {
		t.Fatalf("both lanes must measure from the same start interval: %#v", r.Splits)
	}
}

func TestCrossingUncertaintyIsNotAnAssignment(t *testing.T) {
	trial := domain.Trial{
		ID: "edges",
		Sources: []domain.Source{
			{ID: "timer", Kind: domain.Timer},
			{ID: "pad", Kind: domain.Pad, RawRadius: 2},
			{ID: "camera", Kind: domain.Video},
		},
		Lanes: []domain.Lane{{ID: "lane", Windows: []domain.Window{{From: 10, To: 20}, {From: 20, To: 30}}}},
		Marks: []domain.Mark{
			{ID: "p0", Source: "pad", Ref: domain.Bounds{}},
			{ID: "p1", Source: "pad", Raw: 40, Ref: domain.Bounds{Lo: 40, Hi: 40}},
			{ID: "c0", Source: "camera", Ref: domain.Bounds{}},
			{ID: "c1", Source: "camera", Raw: 40, Ref: domain.Bounds{Lo: 40, Hi: 40}},
		},
		Signals: []domain.Signal{
			{ID: "start", Source: "timer", Kind: domain.Start},
			{ID: "wall", Source: "pad", Lane: "lane", Kind: domain.Touch, Raw: 19},
			{ID: "departure", Source: "camera", Lane: "lane", Kind: domain.Leave, Raw: 20},
		},
	}
	if err := trial.Validate(); err != nil {
		t.Fatal(err)
	}
	r := report.Assemble(exchange.Build(trial))
	for _, b := range r.Replay.Boundaries {
		if b.Touch.Status != "ambiguous" || len(b.Touch.Candidates) != 1 || b.Touch.Signal != "" {
			t.Fatalf("touch must be a candidate only: %#v", b)
		}
	}
	if r.Replay.Boundaries[0].Leave.Status != "missing" || r.Splits[0].Exchange.Time != nil {
		t.Fatal("leave exactly at the upper edge belongs outside the first window")
	}
}
