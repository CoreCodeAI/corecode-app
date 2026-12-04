package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// SessionCaptureSetting is the session_capture_setting option: the switch, the
// per-customer sampling percentage, and the channels whose upstream attempts
// are copied for internal audit. Every channel is captured except the relay's
// own engine channels, which the engine already captures, and any channel named
// in ExcludeChannelIDs.
type SessionCaptureSetting struct {
	Enabled bool `json:"enabled"`
	// SamplePercent captures the customers whose id hashes below it, so a
	// sampled customer is always captured in full.
	SamplePercent int `json:"sample_percent"`
	// ExcludeChannelIDs skips extra channels beyond the engine channels that
	// are detected by their base URL.
	ExcludeChannelIDs []int `json:"exclude_channel_ids"`
}

var sessionCaptureSetting = SessionCaptureSetting{
	Enabled:           false,
	SamplePercent:     100,
	ExcludeChannelIDs: []int{},
}

func init() {
	config.GlobalConfig.Register("session_capture_setting", &sessionCaptureSetting)
}

func GetSessionCaptureSetting() *SessionCaptureSetting {
	return &sessionCaptureSetting
}
