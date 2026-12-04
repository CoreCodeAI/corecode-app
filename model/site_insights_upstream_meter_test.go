package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A counter's cost is the rise between two readings, charged to the day the
// later one falls on: the reading before the range is the baseline, a channel
// first read inside the range charges nothing for its history, and a counter
// that fell charges only its rises.
func TestMeterSpend(t *testing.T) {
	r := InsightsRange{Start: 1000 * 86400, End: 1003 * 86400}
	spent := meterSpend(r, []UpstreamMeterRead{
		// Channel 1: the baseline is before the range, so only the rise from
		// it counts, and each later rise is charged to its own day.
		{ChannelId: 1, ReadAt: 999 * 86400, UsedUSD: 10},
		{ChannelId: 1, ReadAt: 1000*86400 + 60, UsedUSD: 15},
		{ChannelId: 1, ReadAt: 1001*86400 + 60, UsedUSD: 21},
		// Channel 2: first read inside the range, so its 500 of history is
		// not charged; the fall to 500 is a replaced account.
		{ChannelId: 2, ReadAt: 1000*86400 + 60, UsedUSD: 5900},
		{ChannelId: 2, ReadAt: 1001*86400 + 60, UsedUSD: 500},
		{ChannelId: 2, ReadAt: 1002*86400 + 60, UsedUSD: 507},
		// Channel 3: read only after the range ends.
		{ChannelId: 3, ReadAt: 1003 * 86400, UsedUSD: 900},
	})
	assert.Equal(t, map[meterRise]float64{
		{channel: 1, day: 1000 * 86400, read: 1000*86400 + 60}: 5,
		{channel: 1, day: 1001 * 86400, read: 1001*86400 + 60}: 6,
		{channel: 2, day: 1002 * 86400, read: 1002*86400 + 60}: 7,
	}, spent)
}

// The day a rise falls on is the viewer's day, so a reading after the viewer's
// midnight belongs to the day that began at the offset's midnight.
func TestMeterSpendViewerDay(t *testing.T) {
	r := InsightsRange{Start: 1000 * 86400, End: 1002 * 86400, Offset: 8 * 3600}
	spent := meterSpend(r, []UpstreamMeterRead{
		{ChannelId: 1, ReadAt: 999 * 86400, UsedUSD: 0},
		// 20:00 UTC is 04:00 of the next viewer day, which began at 16:00 UTC.
		{ChannelId: 1, ReadAt: 1000*86400 + 20*3600, UsedUSD: 3},
	})
	assert.Equal(t, map[meterRise]float64{
		{channel: 1, day: 1000*86400 + 16*3600, read: 1000*86400 + 20*3600}: 3,
	}, spent)
}
