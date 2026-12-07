package domain

import "testing"

func tickTrial() Trial {
	return Trial{
		ID: "ticks",
		Sources: []Source{
			{ID: "deck", Kind: Timer, RawRadius: 2},
			{ID: "pad", Kind: Pad},
		},
		Lanes: []Lane{{ID: "L1", Windows: []Window{{From: 10, To: 20}}}},
		Signals: []Signal{
			{ID: "horn", Source: "deck", Kind: Start, Raw: 5},
		},
	}
}

func TestDisplayTickValidation(t *testing.T) {
	t.Run("timer reading with a declared tick", func(t *testing.T) {
		trial := tickTrial()
		trial.Signals[0].Tick = 100
		trial.Signals[0].TickMode = TickTruncate
		if err := trial.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("tick without a mode", func(t *testing.T) {
		trial := tickTrial()
		trial.Signals[0].Tick = 100
		if err := trial.Validate(); err == nil {
			t.Fatal("a display tick needs its mode")
		}
	})
	t.Run("mode without a tick", func(t *testing.T) {
		trial := tickTrial()
		trial.Signals[0].TickMode = TickNearest
		if err := trial.Validate(); err == nil {
			t.Fatal("a tick mode needs its tick")
		}
	})
	t.Run("unknown mode", func(t *testing.T) {
		trial := tickTrial()
		trial.Signals[0].Tick = 100
		trial.Signals[0].TickMode = "round"
		if err := trial.Validate(); err == nil {
			t.Fatal("unknown tick mode must be rejected")
		}
	})
	t.Run("tick only on the reference timer", func(t *testing.T) {
		trial := tickTrial()
		trial.Signals = append(trial.Signals,
			Signal{ID: "touch", Source: "pad", Lane: "L1", Kind: Touch, Raw: 12, Tick: 100, TickMode: TickTruncate})
		if err := trial.Validate(); err == nil {
			t.Fatal("pad readings do not have a display tick")
		}
	})
	t.Run("mark may record the tick of its reference reading", func(t *testing.T) {
		trial := tickTrial()
		trial.Marks = []Mark{
			{ID: "near", Source: "pad", Raw: 10, Ref: Bounds{Lo: 10, Hi: 10}, Tick: 100, TickMode: TickNearest},
			{ID: "far", Source: "pad", Raw: 90, Ref: Bounds{Lo: 90, Hi: 90}},
		}
		if err := trial.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("mark tick needs a mode", func(t *testing.T) {
		trial := tickTrial()
		trial.Marks = []Mark{
			{ID: "near", Source: "pad", Raw: 10, Ref: Bounds{Lo: 10, Hi: 10}, Tick: 100},
		}
		if err := trial.Validate(); err == nil {
			t.Fatal("a mark tick needs its mode")
		}
	})
}
