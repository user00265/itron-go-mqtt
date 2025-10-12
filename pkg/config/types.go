package config

// DeviceInfo represents Home Assistant device information
type DeviceInfo struct {
	Device Device `json:"device" yaml:"device"`
}

type Device struct {
	Identifiers []string `json:"identifiers" yaml:"identifiers"`
	Name        string   `json:"name" yaml:"name"`
	Model       string   `json:"model" yaml:"model"`
	SwVersion   string   `json:"sw_version" yaml:"sw_version"`
}

// EndpointConfig represents the configuration for a single endpoint
type EndpointConfig struct {
	Name string                 `yaml:"-"` // Will be set from the map key
	URL  string                 `yaml:"url"`
	Tags map[string]interface{} `yaml:"tags"`
}

// SensorConfig represents Home Assistant sensor configuration
type SensorConfig struct {
	EntityType        string `yaml:"entity_type" json:"entity_type"`
	DeviceClass       string `yaml:"device_class,omitempty" json:"device_class,omitempty"`
	UnitOfMeasurement string `yaml:"unit_of_measurement,omitempty" json:"unit_of_measurement,omitempty"`
	ValueTemplate     string `yaml:"value_template,omitempty" json:"value_template,omitempty"`
	StateClass        string `yaml:"state_class,omitempty" json:"state_class,omitempty"`
}

// MeterInfo represents information retrieved from the meter
type MeterInfo struct {
	LFDI  string `xml:"urn:ieee:std:2030.5:ns lFDI"`
	SwVer string `xml:"urn:ieee:std:2030.5:ns swVer"`
	MfID  string `xml:"urn:ieee:std:2030.5:ns mfID"`
}

// IEEE2030Response represents a generic IEEE 2030.5 XML response
type IEEE2030Response struct {
	XMLName   interface{} `xml:""`
	Namespace string      `xml:"xmlns,attr"`
	Data      interface{} `xml:",any"`
}

// Reading represents a meter reading with its metadata
type Reading struct {
	Value      string      `xml:"urn:ieee:std:2030.5:ns value"`
	TimePeriod *TimePeriod `xml:"urn:ieee:std:2030.5:ns timePeriod,omitempty"`
	TouTier    string      `xml:"urn:ieee:std:2030.5:ns touTier,omitempty"`
}

// TimePeriod represents time period information in readings
type TimePeriod struct {
	Duration string `xml:"urn:ieee:std:2030.5:ns duration"`
	Start    string `xml:"urn:ieee:std:2030.5:ns start"`
}
