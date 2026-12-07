package clock

import (
	"testing"

	"relayclock/internal/domain"
)

func TestProjectionRoundsOutward(t *testing.T) {
	t.Run("fraction and interval", func(t *testing.T) {
		model := New(domain.Trial{
			Sources: []domain.Source{{ID: "v", Kind: domain.Video}},
			Marks: []domain.Mark{
				{ID: "end", Source: "v", Raw: 3, Ref: domain.Bounds{Lo: 10, Hi: 12}},
				{ID: "begin", Source: "v", Ref: domain.Bounds{Lo: 1, Hi: 2}},
			},
		})
		o := model.Project(domain.Signal{Source: "v", Raw: 2})
		if o.Time == nil || *o.Time != (domain.Bounds{Lo: 7, Hi: 9}) || len(o.Marks) != 2 || o.Marks[0] != "begin" {
			t.Fatalf("unexpected projection: %#v", o)
		}
	})
	t.Run("wide multiplication", func(t *testing.T) {
		max := domain.MaxCoordinate
		model := New(domain.Trial{
			Sources: []domain.Source{{ID: "v", Kind: domain.Video, RawRadius: 1}},
			Marks: []domain.Mark{
				{ID: "begin", Source: "v", Ref: domain.Bounds{}},
				{ID: "end", Source: "v", Raw: max, Ref: domain.Bounds{Lo: max, Hi: max}},
			},
		})
		o := model.Project(domain.Signal{Source: "v", Raw: max / 2})
		if o.Time == nil || *o.Time != (domain.Bounds{Lo: max/2 - 1, Hi: max/2 + 1}) {
			t.Fatalf("unexpected projection: %#v", o)
		}
		if o := model.Project(domain.Signal{Source: "v", Raw: max}); o.Time != nil || o.Status != "outside_calibration" {
			t.Fatalf("raw uncertainty must be supported by both marks: %#v", o)
		}
	})
}

func TestDisplayTickRanges(t *testing.T) {
	cases := []struct {
		name      string
		raw, tick int64
		mode      domain.TickMode
		lo, hi    int64
	}{
		{"truncate keeps the reading and the remainder above", 15200, 100, domain.TickTruncate, 15200, 15299},
		{"nearest centers the tick on the reading", 15200, 100, domain.TickNearest, 15150, 15249},
		{"nearest odd tick stays symmetric", 40, 5, domain.TickNearest, 38, 42},
		{"nearest may reach before zero", 20, 100, domain.TickNearest, -30, 69},
		{"one millisecond tick is exact either way", 77, 1, domain.TickTruncate, 77, 77},
		{"nearest one millisecond", 77, 1, domain.TickNearest, 77, 77},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if lo, hi := quantize(tc.raw, tc.tick, tc.mode); lo != tc.lo || hi != tc.hi {
				t.Fatalf("quantize(%d, %d, %s) = [%d, %d], want [%d, %d]", tc.raw, tc.tick, tc.mode, lo, hi, tc.lo, tc.hi)
			}
		})
	}
}

func TestTimerProjectionUsesDeclaredTick(t *testing.T) {
	model := New(domain.Trial{Sources: []domain.Source{{ID: "deck", Kind: domain.Timer, RawRadius: 2}}})
	truncated := model.Project(domain.Signal{Source: "deck", Kind: domain.Start, Raw: 15200, Tick: 100, TickMode: domain.TickTruncate})
	if truncated.Time == nil || *truncated.Time != (domain.Bounds{Lo: 15198, Hi: 15301}) {
		t.Fatalf("truncated reading with device radius: %#v", truncated.Time)
	}
	nearest := model.Project(domain.Signal{Source: "deck", Kind: domain.Start, Raw: 15200, Tick: 100, TickMode: domain.TickNearest})
	if nearest.Time == nil || *nearest.Time != (domain.Bounds{Lo: 15148, Hi: 15251}) {
		t.Fatalf("nearest reading with device radius: %#v", nearest.Time)
	}
	if *truncated.Time == *nearest.Time {
		t.Fatal("nearest and truncate must produce different ranges")
	}
	plain := model.Project(domain.Signal{Source: "deck", Kind: domain.Start, Raw: 15200})
	if plain.Time == nil || *plain.Time != (domain.Bounds{Lo: 15198, Hi: 15202}) {
		t.Fatalf("reading without a tick keeps the device radius only: %#v", plain.Time)
	}
	if nearest.RawRadius != 2 {
		t.Fatalf("observation must carry the device radius: %#v", nearest)
	}
}

func TestObservationKeepsMarkTicks(t *testing.T) {
	model := New(domain.Trial{
		Sources: []domain.Source{{ID: "pad", Kind: domain.Pad, RawRadius: 3}},
		Marks: []domain.Mark{
			{ID: "near", Source: "pad", Raw: 100, Ref: domain.Bounds{Lo: 98, Hi: 102}, Tick: 100, TickMode: domain.TickTruncate},
			{ID: "far", Source: "pad", Raw: 900, Ref: domain.Bounds{Lo: 898, Hi: 902}, Tick: 100, TickMode: domain.TickTruncate},
		},
	})
	o := model.Project(domain.Signal{Source: "pad", Kind: domain.Touch, Raw: 500})
	if o.Time == nil || *o.Time != (domain.Bounds{Lo: 495, Hi: 505}) || o.RawRadius != 3 {
		t.Fatalf("unexpected projection: %#v", o)
	}
	if len(o.MarkTicks) != 1 || o.MarkTicks[0] != 100 {
		t.Fatalf("mark ticks must be kept distinct: %#v", o.MarkTicks)
	}
}
