package health

// Reset is what reset, data snapshot and data restore did to each store,
// and what up did when it saved the reset point.
type Reset struct {
	Point  string   `json:"point"`
	Action string   `json:"action"` // saved or restored
	TookMS int64    `json:"took_ms"`
	Stores []*Store `json:"stores"`
}

// Store is one data store's part of a reset point.
type Store struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`  // postgres, redis, wiremock or the kind envstack can't reset yet
	State     string   `json:"state"` // saved, restored, not_reset or failed
	Databases []string `json:"databases,omitempty"`
	Keys      *int     `json:"keys,omitempty"`
	// ClosedConnections counts the connections envstack closed because
	// they would have blocked the save or the restore.
	ClosedConnections int    `json:"closed_connections,omitempty"`
	Detail            string `json:"detail,omitempty"`
	Fix               string `json:"fix,omitempty"`
}

// Failed reports whether any store failed.
func (r *Reset) Failed() bool {
	if r == nil {
		return false
	}
	for _, s := range r.Stores {
		if s.State == "failed" {
			return true
		}
	}
	return false
}
