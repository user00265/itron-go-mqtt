package endpoint

import (
	"fmt"
	"os"
	"time"

	"github.com/avast/retry-go/v4"
	"github.com/user00265/itron-go-mqtt/pkg/config"
	"github.com/user00265/itron-go-mqtt/pkg/logger"
	"github.com/user00265/itron-go-mqtt/pkg/mqtt"
	"github.com/user00265/itron-go-mqtt/pkg/parser"
	"github.com/user00265/itron-go-mqtt/pkg/tls"
	"gopkg.in/yaml.v3"
)

// Manager handles all endpoint operations
type Manager struct {
	endpoints     []*Endpoint
	xmlParser     *parser.XMLParser
	mqttClient    *mqtt.Client
	deviceInfo    *config.DeviceInfo
	baseURL       string
	sslConnection tls.SSLConnection
}

// Endpoint represents a single meter endpoint
type Endpoint struct {
	Name        string
	URL         string
	Tags        map[string]interface{}
	StateTopics map[string]string // Maps sensor names to MQTT topics
	parser      *parser.XMLParser
	mqttClient  *mqtt.Client
	baseURL     string
	connection  tls.SSLConnection
}

// NewManager creates a new endpoint manager
func NewManager(baseURL string, sslConnection tls.SSLConnection, mqttClient *mqtt.Client, deviceInfo *config.DeviceInfo) *Manager {
	return &Manager{
		endpoints:     make([]*Endpoint, 0),
		xmlParser:     parser.NewXMLParser(),
		mqttClient:    mqttClient,
		deviceInfo:    deviceInfo,
		baseURL:       baseURL,
		sslConnection: sslConnection,
	}
}

// LoadEndpoints loads endpoint configurations from a YAML file
func (m *Manager) LoadEndpoints(filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read endpoints file: %w", err)
	}

	var endpointConfigs []map[string]config.EndpointConfig
	if err := yaml.Unmarshal(data, &endpointConfigs); err != nil {
		return fmt.Errorf("failed to parse endpoints YAML: %w", err)
	}

	// Convert to endpoint objects
	for _, endpointMap := range endpointConfigs {
		for name, endpointConfig := range endpointMap {
			endpoint := &Endpoint{
				Name:        name,
				URL:         endpointConfig.URL,
				Tags:        endpointConfig.Tags,
				StateTopics: make(map[string]string),
				parser:      m.xmlParser,
				mqttClient:  m.mqttClient,
				baseURL:     m.baseURL,
				connection:  m.sslConnection,
			}

			// Setup MQTT configuration for this endpoint
			if err := endpoint.setupMQTTConfig(m.deviceInfo); err != nil {
				logger.Warnf("Failed to setup MQTT config for endpoint %s: %v", name, err)
				continue
			}

			m.endpoints = append(m.endpoints, endpoint)
		}
	}

	logger.Infof("Loaded %d endpoints", len(m.endpoints))
	return nil
}

// setupMQTTConfig configures MQTT topics and Home Assistant discovery for the endpoint
func (e *Endpoint) setupMQTTConfig(deviceInfo *config.DeviceInfo) error {
	for tagKey, tagConfig := range e.Tags {
		switch v := tagConfig.(type) {
		case map[string]interface{}:
			// Simple sensor configuration
			sensorConfig := &config.SensorConfig{}
			if entityType, ok := v["entity_type"].(string); ok {
				sensorConfig.EntityType = entityType
			}
			if deviceClass, ok := v["device_class"].(string); ok {
				sensorConfig.DeviceClass = deviceClass
			}
			if unit, ok := v["unit_of_measurement"].(string); ok {
				sensorConfig.UnitOfMeasurement = unit
			}
			if template, ok := v["value_template"].(string); ok {
				sensorConfig.ValueTemplate = template
			}
			if stateClass, ok := v["state_class"].(string); ok {
				sensorConfig.StateClass = stateClass
			}

			// Publish sensor config and get state topic
			stateTopic, err := e.mqttClient.PublishSensorConfig(e.Name, tagKey, sensorConfig)
			if err != nil {
				return fmt.Errorf("failed to publish sensor config for %s: %w", tagKey, err)
			}
			e.StateTopics[tagKey] = stateTopic

		case []interface{}:
			// Array of nested sensors (like timePeriod)
			for _, item := range v {
				if itemMap, ok := item.(map[string]interface{}); ok {
					for nestedKey, nestedConfig := range itemMap {
						if nestedConfigMap, ok := nestedConfig.(map[string]interface{}); ok {
							sensorConfig := &config.SensorConfig{}
							if entityType, ok := nestedConfigMap["entity_type"].(string); ok {
								sensorConfig.EntityType = entityType
							}
							if deviceClass, ok := nestedConfigMap["device_class"].(string); ok {
								sensorConfig.DeviceClass = deviceClass
							}
							if unit, ok := nestedConfigMap["unit_of_measurement"].(string); ok {
								sensorConfig.UnitOfMeasurement = unit
							}
							if template, ok := nestedConfigMap["value_template"].(string); ok {
								sensorConfig.ValueTemplate = template
							}
							if stateClass, ok := nestedConfigMap["state_class"].(string); ok {
								sensorConfig.StateClass = stateClass
							}

							fullKey := tagKey + nestedKey
							stateTopic, err := e.mqttClient.PublishSensorConfig(e.Name, fullKey, sensorConfig)
							if err != nil {
								logger.Warnf("Failed to publish sensor config for %s: %v", fullKey, err)
								continue
							}
							e.StateTopics[fullKey] = stateTopic
						}
					}
				}
			}
		}
	}
	return nil
}

// Query queries the endpoint and returns parsed readings
func (e *Endpoint) Query() (map[string]string, error) {
	fullURL := e.baseURL + e.URL

	// Create HTTP request
	httpRequest := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: itron-go-mqtt/1.0\r\nAccept: */*\r\nConnection: keep-alive\r\n\r\n",
		e.URL, e.baseURL)

	// Send request with retry logic
	var response []byte
	err := retry.Do(
		func() error {
			logger.Debugf("Querying endpoint: %s", fullURL)

			// Write request
			_, err := tls.WriteData(e.connection, []byte(httpRequest))
			if err != nil {
				return fmt.Errorf("failed to write request: %w", err)
			}

			// Read response
			resp, err := e.readHTTPResponse()
			if err != nil {
				return fmt.Errorf("failed to read response: %w", err)
			}
			response = resp
			return nil
		},
		retry.Attempts(3),
		retry.Delay(time.Second),
		retry.OnRetry(func(n uint, err error) {
			logger.Warnf("Retry %d for endpoint %s: %v", n+1, e.Name, err)
		}),
	)

	if err != nil {
		return nil, fmt.Errorf("failed to query endpoint %s after retries: %w", e.Name, err)
	}

	// Parse XML response
	readings, err := e.parser.ParseReading(response, e.Tags)
	if err != nil {
		return nil, fmt.Errorf("failed to parse response for endpoint %s: %w", e.Name, err)
	}

	return readings, nil
}

// readHTTPResponse reads and parses HTTP response from SSL connection
func (e *Endpoint) readHTTPResponse() ([]byte, error) {
	var response []byte
	buffer := make([]byte, 4096)

	for {
		n, err := tls.ReadData(e.connection, buffer)
		if err != nil {
			if n == 0 {
				break // Connection closed
			}
			return nil, fmt.Errorf("SSL read error: %w", err)
		}
		if n == 0 {
			break
		}
		response = append(response, buffer[:n]...)

		// Check if we have a complete HTTP response
		responseStr := string(response)
		if e.isHTTPResponseComplete(responseStr) {
			break
		}
	}

	// Extract body from HTTP response
	return e.extractHTTPBody(response), nil
}

// isHTTPResponseComplete checks if we have received a complete HTTP response
func (e *Endpoint) isHTTPResponseComplete(response string) bool {
	// Look for end of headers
	headerEnd := "\r\n\r\n"
	headerEndIndex := len(response)
	for i := 0; i < len(response)-3; i++ {
		if response[i:i+4] == headerEnd {
			headerEndIndex = i + 4
			break
		}
	}

	if headerEndIndex >= len(response) {
		return false // Headers not complete
	}

	// For simplicity, assume response is complete if we have headers + some body
	// In production, you'd want to parse Content-Length header
	return len(response) > headerEndIndex+10
}

// extractHTTPBody extracts the XML body from HTTP response
func (e *Endpoint) extractHTTPBody(response []byte) []byte {
	responseStr := string(response)
	headerEnd := "\r\n\r\n"

	headerEndIndex := 0
	for i := 0; i < len(responseStr)-3; i++ {
		if responseStr[i:i+4] == headerEnd {
			headerEndIndex = i + 4
			break
		}
	}

	if headerEndIndex > 0 && headerEndIndex < len(response) {
		return response[headerEndIndex:]
	}

	return response // Return full response if can't find headers
}

// PublishReadings publishes readings to MQTT
func (e *Endpoint) PublishReadings(readings map[string]string) error {
	publishMap := make(map[string]string)

	for sensorName, value := range readings {
		if topic, exists := e.StateTopics[sensorName]; exists {
			publishMap[topic] = value
		}
	}

	return e.mqttClient.PublishReadings(publishMap)
}

// Run executes a single query cycle for the endpoint
func (e *Endpoint) Run() error {
	readings, err := e.Query()
	if err != nil {
		return err
	}

	return e.PublishReadings(readings)
}

// RunAll runs all endpoints
func (m *Manager) RunAll() error {
	for _, endpoint := range m.endpoints {
		if err := endpoint.Run(); err != nil {
			logger.Warnf("Error running endpoint %s: %v", endpoint.Name, err)
			// Continue with other endpoints
		}
	}
	return nil
}

// GetEndpoints returns all configured endpoints
func (m *Manager) GetEndpoints() []*Endpoint {
	return m.endpoints
}
