package main

// Snapshot is the wire format shared with the firmware. See docs/PLAN.md.
type Snapshot struct {
	Version  int       `json:"v"`
	Now      int64     `json:"now"` // Unix seconds, so the board needs no NTP
	TZ       int       `json:"tz"`  // local offset from UTC in seconds
	Accounts []Account `json:"accounts"`
	Credits  []Credit  `json:"credits"`
}

// Account is one Claude login and its limits.
type Account struct {
	Name   string  `json:"name"`
	Plan   string  `json:"plan,omitempty"`
	AsOf   int64   `json:"as_of"` // 0 when no reading has succeeded yet
	Limits []Limit `json:"limits"`
}

// Limit is one usage window.
type Limit struct {
	Label  string  `json:"label"`
	Used   float64 `json:"used"`   // percent
	Resets int64   `json:"resets"` // Unix seconds, 0 when unknown
	Window int64   `json:"window"` // length in seconds
}

// Credit is money on a pay-as-you-go platform, in US dollars.
type Credit struct {
	Name  string  `json:"name"`
	Used  float64 `json:"used"`
	Total float64 `json:"total,omitempty"` // budget or purchased credit, 0 when unknown
}
