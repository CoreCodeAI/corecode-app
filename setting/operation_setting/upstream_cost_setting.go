package operation_setting

// UpstreamCostSyncEnabled lets the master read what each enabled channel's
// upstream site charged for its key (service/upstream_cost_task.go). It is on
// by default, as corecode.live runs it. A deployment that shares channel keys
// with another one turns it off: an upstream's log of a shared key holds both
// deployments' requests, so reading it would copy the other one's traffic
// into this database.
var UpstreamCostSyncEnabled = true
