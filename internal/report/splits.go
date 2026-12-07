package report

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"

	"relayclock/internal/clock"
	"relayclock/internal/domain"
	"relayclock/internal/exchange"
)

type Measurement struct {
	Status string         `json:"status"`
	Time   *domain.Bounds `json:"duration,omitempty"`
	From   exchange.Pick  `json:"from"`
	To     exchange.Pick  `json:"to"`
}

type Split struct {
	Lane     string       `json:"lane"`
	Leg      int          `json:"leg"`
	Swim     Measurement  `json:"swim"`
	Exchange *Measurement `json:"exchange,omitempty"`
}

type Review struct {
	Replay exchange.Replay `json:"replay"`
	Splits []Split         `json:"splits"`
}

func Assemble(replay exchange.Replay) Review {
	result := Review{Replay: replay, Splits: make([]Split, 0, len(replay.Boundaries))}
	times := make(map[string]*domain.Bounds)
	for _, observation := range replay.Observations {
		times[observation.Signal.ID] = observation.Time
	}
	starts := make(map[string]exchange.Pick)
	for _, b := range replay.Boundaries {
		from, ok := starts[b.Lane]
		if !ok {
			from = replay.Start
		}
		split := Split{
			Lane: b.Lane, Leg: b.Leg,
			Swim: difference(times, from, b.Touch, false),
		}
		if b.Leave != nil {
			gap := difference(times, b.Touch, *b.Leave, true)
			split.Exchange = &gap
			starts[b.Lane] = *b.Leave
		}
		result.Splits = append(result.Splits, split)
	}
	return result
}

func difference(times map[string]*domain.Bounds, from, to exchange.Pick, signed bool) Measurement {
	m := Measurement{Status: "unresolved", From: from, To: to}
	a, b := times[from.Signal], times[to.Signal]
	if a == nil || b == nil {
		return m
	}
	lo, hi := b.Lo-a.Hi, b.Hi-a.Lo
	m.Status = "bounded"
	if !signed && hi < 0 {
		m.Status = "order_conflict"
		return m
	}
	if !signed && lo < 0 {
		m.Status = "order_uncertain"
		lo = 0
	}
	m.Time = &domain.Bounds{Lo: lo, Hi: hi}
	return m
}

// endpointQuanta keeps the two uncertainty ingredients of a picked signal
// visible side by side: the display tick behind the reading (its own, or
// the ticks of the calibration marks that mapped it) and the device's
// native measurement radius.
type endpointQuanta struct {
	tick   string
	radius string
}

func quantaBySignal(observations []clock.Observation) map[string]endpointQuanta {
	quanta := make(map[string]endpointQuanta, len(observations))
	for _, o := range observations {
		q := endpointQuanta{radius: strconv.FormatInt(o.RawRadius, 10)}
		switch {
		case o.Signal.Tick > 0:
			q.tick = strconv.FormatInt(o.Signal.Tick, 10)
		case len(o.MarkTicks) > 0:
			ticks := make([]string, len(o.MarkTicks))
			for i, tick := range o.MarkTicks {
				ticks[i] = strconv.FormatInt(tick, 10)
			}
			q.tick = strings.Join(ticks, " ")
		}
		quanta[o.Signal.ID] = q
	}
	return quanta
}

func WriteCSV(w io.Writer, review Review) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"trial", "revision", "lane", "leg", "kind", "status", "lower_ms", "upper_ms",
		"from_status", "from_signal", "to_status", "to_signal",
		"from_display_tick_ms", "from_device_radius", "to_display_tick_ms", "to_device_radius",
	}); err != nil {
		return err
	}
	quanta := quantaBySignal(review.Replay.Observations)
	for _, split := range review.Splits {
		write := func(kind string, m Measurement) error {
			lo, hi := "", ""
			if m.Time != nil {
				lo = strconv.FormatInt(m.Time.Lo, 10)
				hi = strconv.FormatInt(m.Time.Hi, 10)
			}
			from, to := quanta[m.From.Signal], quanta[m.To.Signal]
			return out.Write([]string{
				review.Replay.Trial, strconv.FormatUint(review.Replay.Revision, 10),
				split.Lane, strconv.Itoa(split.Leg), kind, m.Status, lo, hi,
				m.From.Status, m.From.Signal, m.To.Status, m.To.Signal,
				from.tick, from.radius, to.tick, to.radius,
			})
		}
		if err := write("swim", split.Swim); err != nil {
			return err
		}
		if split.Exchange != nil {
			if err := write("exchange", *split.Exchange); err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}
