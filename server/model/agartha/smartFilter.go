package model

// SmartFilter chooses devices from other device lists. A device list with a filter lists no devices
// of its own: they are found again each time it is used, among the lists that the user may use.
type SmartFilter struct {
	// Sources are the device lists to look in; empty for all of them.
	Sources []uint `json:"sources"`
	// Names are patterns such as pi-*, of which the name of a device matches one. Empty for any.
	Names []string `json:"names"`
	// Groups, of which a device is in one, directly or through a child group. Empty for any.
	Groups []string `json:"groups"`
	// Variables and Facts must all match: the value as text matches the pattern.
	Variables []Condition `json:"variables"`
	Facts     []Condition `json:"facts"`
}

// Condition compares a variable or fact with a pattern, such as site = lobby or ansible_architecture
// = arm*. Facts can name a nested key with dots, such as ansible_default_ipv4.address.
type Condition struct {
	Key   string `json:"key" example:"site"`
	Value string `json:"value" example:"lobby"`
}
