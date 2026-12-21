package model

// Device is something that Ansible manages without a Salt minion, such as a Raspberry Pi.
type Device struct {
	Name string `json:"name" example:"pi-lobby"`
	// Address is a host name or an IP address. Without one, Ansible uses the name.
	Address string `json:"address,omitempty" example:"192.0.2.10"`
	// Port is 0 for Ansible's default.
	Port int `json:"port,omitempty" example:"22"`
	// User wins over the user of the credentials.
	User      string         `json:"user,omitempty" example:"pi"`
	Groups    []string       `json:"groups,omitempty"`
	Variables map[string]any `json:"variables,omitempty" swaggertype:"object"`
	// HostKeys are the public SSH keys that the device may identify itself with.
	HostKeys []string `json:"host_keys,omitempty"`
}

// DeviceGroup gives variables to a group of devices, or puts groups into another one.
type DeviceGroup struct {
	Name      string         `json:"name" example:"displays"`
	Variables map[string]any `json:"variables,omitempty" swaggertype:"object"`
	Children  []string       `json:"children,omitempty"`
}

// DeviceList is the contents of an inventory that lists devices.
type DeviceList struct {
	Devices []Device      `json:"devices"`
	Groups  []DeviceGroup `json:"groups,omitempty"`
	// Variables are for all devices.
	Variables map[string]any `json:"variables,omitempty" swaggertype:"object"`
}

// DeviceTarget is what a run from a runner works on: the devices as they were when it started.
type DeviceTarget struct {
	// Runner is the minion from which Ansible reaches the devices.
	Runner string     `json:"runner"`
	List   DeviceList `json:"list"`
}
