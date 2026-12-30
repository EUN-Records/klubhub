package artwork

// productionControl is what the real client dials with.
var productionControl = artworkDialer.Control

// The test servers listen on loopback, which the real client refuses.
func init() { artworkDialer.Control = nil }
