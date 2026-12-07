package clock

import (
	"math/big"
	"sort"

	"relayclock/internal/domain"
)

type Observation struct {
	Signal domain.Signal  `json:"signal"`
	Time   *domain.Bounds `json:"time,omitempty"`
	Marks  []string       `json:"marks,omitempty"`
	// MarkTicks lists the distinct display ticks declared by the calibration
	// marks above, so a mapped reading can be traced back to the master
	// clock precision behind its reference interval.
	MarkTicks []int64 `json:"mark_ticks_ms,omitempty"`
	// RawRadius is the device's native measurement radius, kept next to the
	// projected interval so its share of the width stays visible.
	RawRadius int64  `json:"raw_radius"`
	Status    string `json:"status"`
}

type Model struct {
	sources map[string]domain.Source
	marks   map[string][]domain.Mark
}

// New uses a validated trial and keeps the original signal coordinates intact.
func New(t domain.Trial) Model {
	m := Model{
		sources: make(map[string]domain.Source),
		marks:   make(map[string][]domain.Mark),
	}
	for _, src := range t.Sources {
		m.sources[src.ID] = src
	}
	for _, mark := range t.Marks {
		m.marks[mark.Source] = append(m.marks[mark.Source], mark)
	}
	for _, pair := range m.marks {
		if len(pair) == 2 && pair[0].Raw > pair[1].Raw {
			pair[0], pair[1] = pair[1], pair[0]
		}
	}
	return m
}

func (m Model) Project(signal domain.Signal) Observation {
	source := m.sources[signal.Source]
	o := Observation{Signal: signal, RawRadius: source.RawRadius}
	if source.Kind == domain.Timer {
		// The timer is already in reference milliseconds. A declared display
		// tick first turns the on-screen reading into the range it stands
		// for; the device radius then widens that range on both sides.
		lo, hi := signal.Raw, signal.Raw
		if signal.Tick > 0 {
			lo, hi = quantize(signal.Raw, signal.Tick, signal.TickMode)
		}
		o.Time = &domain.Bounds{Lo: lo - source.RawRadius, Hi: hi + source.RawRadius}
		o.Status = "mapped"
		return o
	}
	rawLo, rawHi := signal.Raw-source.RawRadius, signal.Raw+source.RawRadius
	pair := m.marks[signal.Source]
	ticks := make(map[int64]bool)
	for _, mark := range pair {
		o.Marks = append(o.Marks, mark.ID)
		if mark.Tick > 0 && !ticks[mark.Tick] {
			ticks[mark.Tick] = true
			o.MarkTicks = append(o.MarkTicks, mark.Tick)
		}
	}
	sort.Slice(o.MarkTicks, func(i, j int) bool { return o.MarkTicks[i] < o.MarkTicks[j] })
	if len(pair) != 2 {
		o.Status = "uncalibrated"
		return o
	}
	a, b := pair[0], pair[1]
	if rawLo < a.Raw || rawHi > b.Raw {
		o.Status = "outside_calibration"
		return o
	}
	width := b.Raw - a.Raw
	o.Time = &domain.Bounds{
		Lo: interpolate(a.Ref.Lo, b.Ref.Lo, rawLo-a.Raw, width, false),
		Hi: interpolate(a.Ref.Hi, b.Ref.Hi, rawHi-a.Raw, width, true),
	}
	o.Status = "mapped"
	return o
}

// quantize converts an on-screen reading into the closed millisecond
// interval it represents under the declared display tick. A truncated
// display of d stands for [d, d+tick); a nearest-tick display stands for
// the tick-wide interval centered on d, with exact midpoints rounding up.
// Both are reported as closed intervals over whole milliseconds.
func quantize(raw, tick int64, mode domain.TickMode) (lo, hi int64) {
	if mode == domain.TickTruncate {
		return raw, raw + tick - 1
	}
	lo = raw - tick/2
	return lo, lo + tick - 1
}

// All terms are nonnegative. Using a wide numerator avoids overflow even
// when the native clock and the reference clock are both near their limits.
func interpolate(first, last, offset, width int64, roundUp bool) int64 {
	numerator := new(big.Int).Mul(big.NewInt(last-first), big.NewInt(offset))
	var quotient, remainder big.Int
	quotient.QuoRem(numerator, big.NewInt(width), &remainder)
	result := first + quotient.Int64()
	if roundUp && remainder.Sign() != 0 {
		result++
	}
	return result
}
