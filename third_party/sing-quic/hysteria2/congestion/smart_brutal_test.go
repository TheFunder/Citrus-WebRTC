package congestion

import (
	"testing"
	"time"

	"github.com/metacubex/quic-go/congestion"
	"github.com/metacubex/quic-go/monotime"
	"github.com/metacubex/sing/common/logger"
)

type fakeRTTStats struct {
	minRTT      time.Duration
	smoothedRTT time.Duration
}

func (f fakeRTTStats) MinRTT() time.Duration                  { return f.minRTT }
func (f fakeRTTStats) LatestRTT() time.Duration               { return f.smoothedRTT }
func (f fakeRTTStats) SmoothedRTT() time.Duration             { return f.smoothedRTT }
func (f fakeRTTStats) MeanDeviation() time.Duration           { return 0 }
func (f fakeRTTStats) MaxAckDelay() time.Duration             { return 0 }
func (f fakeRTTStats) PTO(includeMaxAckDelay bool) time.Duration { return 0 }
func (f fakeRTTStats) UpdateRTT(time.Duration, time.Duration) {}
func (f fakeRTTStats) SetMaxAckDelay(time.Duration)           {}
func (f fakeRTTStats) SetInitialRTT(time.Duration)            {}

func TestSmartBrutalDampensSevereLoss(t *testing.T) {
	bs := NewSmartBrutalSender(10_000_000, false, logger.NOP())
	bs.SetRTTStatsProvider(fakeRTTStats{minRTT: 30 * time.Millisecond, smoothedRTT: 40 * time.Millisecond})

	// 40% ACK rate (60% loss) with >50 samples should dampen below 1.0x instead of inflating to 1.25x.
	acked := make([]congestion.AckedPacketInfo, 40)
	lost := make([]congestion.LostPacketInfo, 60)
	bs.OnCongestionEventEx(0, monotime.FromTime(time.Unix(100, 0)), acked, lost)

	effective := bs.pacingMultiplier / bs.ackRate
	if effective >= 0.80 || effective <= 0.65 {
		t.Fatalf("expected Smart-Brutal effective rate ~0.70x at 40%% ACK rate, got %.3fx (mult=%.3f ackRate=%.3f)",
			effective, bs.pacingMultiplier, bs.ackRate)
	}
}

func TestSmartBrutalAntiBufferbloat(t *testing.T) {
	bs := NewSmartBrutalSender(10_000_000, false, logger.NOP())
	bs.SetRTTStatsProvider(fakeRTTStats{minRTT: 25 * time.Millisecond, smoothedRTT: 150 * time.Millisecond})

	// 95% ACK rate, but smoothedRTT > 2.5*minRTT and > 120ms -> 0.85x relief.
	acked := make([]congestion.AckedPacketInfo, 95)
	lost := make([]congestion.LostPacketInfo, 5)
	bs.OnCongestionEventEx(0, monotime.FromTime(time.Unix(100, 0)), acked, lost)

	if bs.pacingMultiplier != 0.85 {
		t.Fatalf("expected anti-bufferbloat pacingMultiplier=0.85, got %.3f", bs.pacingMultiplier)
	}
}
