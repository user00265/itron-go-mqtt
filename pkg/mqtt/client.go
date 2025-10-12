package mqtt

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/user00265/itron-go-mqtt/pkg/config"
	"github.com/user00265/itron-go-mqtt/pkg/logger"
)

// Client wraps the MQTT client functionality
type Client struct {
	client          mqtt.Client
	topicPrefix     string
	deviceInfo      *config.DeviceInfo
	integrationName string
}

// NewClient creates a new MQTT client
func NewClient(integrationName string, deviceInfo *config.DeviceInfo) (*Client, error) {
	// Get MQTT configuration from environment
	server := os.Getenv("MQTT_SERVER")
	if server == "" {
		server = "localhost"
	}

	portStr := os.Getenv("MQTT_PORT")
	port := 1883
	if portStr != "" {
		if p, err := strconv.Atoi(portStr); err == nil {
			port = p
		}
	}

	username := os.Getenv("MQTT_USER")
	password := os.Getenv("MQTT_PASSWORD")
	topicPrefix := os.Getenv("MQTT_TOPIC_PREFIX")
	if topicPrefix == "" {
		topicPrefix = "homeassistant/"
	}

	// Create MQTT client options
	opts := mqtt.NewClientOptions()
	opts.AddBroker(fmt.Sprintf("tcp://%s:%d", server, port))
	opts.SetClientID(fmt.Sprintf("itron-meter-%s", deviceInfo.Device.Identifiers[0]))
	opts.SetCleanSession(true)
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(5 * time.Second)
	opts.SetMaxReconnectInterval(30 * time.Second)

	if username != "" && password != "" {
		opts.SetUsername(username)
		opts.SetPassword(password)
	}

	// Set connection handlers
	opts.SetOnConnectHandler(func(client mqtt.Client) {
		logger.Info("Connected to MQTT broker")
	})

	opts.SetConnectionLostHandler(func(client mqtt.Client, err error) {
		logger.Errorf("MQTT connection lost: %v", err)
	})

	// Create and connect client
	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		return nil, fmt.Errorf("failed to connect to MQTT broker: %w", token.Error())
	}

	return &Client{
		client:          client,
		topicPrefix:     topicPrefix,
		deviceInfo:      deviceInfo,
		integrationName: integrationName,
	}, nil
}

// Close disconnects the MQTT client
func (c *Client) Close() {
	if c.client.IsConnected() {
		c.client.Disconnect(250)
	}
}

// PublishDeviceConfig publishes the main device configuration for Home Assistant discovery
func (c *Client) PublishDeviceConfig() error {
	deviceName := strings.ReplaceAll(strings.ToLower(c.integrationName), " ", "_")
	stateTopic := fmt.Sprintf("%sdevice/energy/%s", c.topicPrefix, deviceName)

	configPayload := map[string]interface{}{
		"name":         c.integrationName,
		"device_class": "energy",
		"state_topic":  stateTopic,
		"unique_id":    c.deviceInfo.Device.Identifiers[0],
		"device":       c.deviceInfo.Device,
	}

	configJSON, err := json.Marshal(configPayload)
	if err != nil {
		return fmt.Errorf("failed to marshal device config: %w", err)
	}

	logger.Debugf("Publishing device config to: %s", stateTopic)
	token := c.client.Publish(stateTopic, 0, true, configJSON)
	if token.Wait() && token.Error() != nil {
		return fmt.Errorf("failed to publish device config: %w", token.Error())
	}

	return nil
}

// PublishSensorConfig publishes sensor configuration for Home Assistant discovery
func (c *Client) PublishSensorConfig(endpointName, sensorName string, sensorConfig *config.SensorConfig) (string, error) {
	// Create MQTT-friendly names
	mqttEndpointName := strings.ReplaceAll(endpointName, " ", "_")
	mqttSensorName := strings.ReplaceAll(sensorName, " ", "_")

	// Generate unique ID
	uniqueID := fmt.Sprintf("%s_%s_%s",
		strings.ToLower(strings.ReplaceAll(c.deviceInfo.Device.Name, " ", "_")),
		strings.ToLower(mqttEndpointName),
		strings.ToLower(mqttSensorName))

	// Create state topic
	stateTopic := fmt.Sprintf("%s%s/%s/%s/state",
		c.topicPrefix,
		sensorConfig.EntityType,
		mqttEndpointName,
		mqttSensorName)

	// Create config topic
	configTopic := fmt.Sprintf("%s%s/%s/%s/config",
		c.topicPrefix,
		sensorConfig.EntityType,
		mqttEndpointName,
		mqttSensorName)

	// Build configuration payload
	configPayload := map[string]interface{}{
		"name":        fmt.Sprintf("%s %s", endpointName, sensorName),
		"state_topic": stateTopic,
		"unique_id":   uniqueID,
		"device":      c.deviceInfo.Device,
	}

	// Add optional fields
	if sensorConfig.DeviceClass != "" {
		configPayload["device_class"] = sensorConfig.DeviceClass
	}
	if sensorConfig.UnitOfMeasurement != "" {
		configPayload["unit_of_measurement"] = sensorConfig.UnitOfMeasurement
	}
	if sensorConfig.ValueTemplate != "" {
		configPayload["value_template"] = sensorConfig.ValueTemplate
	}
	if sensorConfig.StateClass != "" {
		configPayload["state_class"] = sensorConfig.StateClass
	}

	configJSON, err := json.Marshal(configPayload)
	if err != nil {
		return "", fmt.Errorf("failed to marshal sensor config: %w", err)
	}

	logger.Debugf("Publishing sensor config to: %s", configTopic)
	token := c.client.Publish(configTopic, 0, true, configJSON)
	if token.Wait() && token.Error() != nil {
		return "", fmt.Errorf("failed to publish sensor config: %w", token.Error())
	}

	return stateTopic, nil
}

// PublishReading publishes a meter reading to the specified topic
func (c *Client) PublishReading(topic, value string) error {
	logger.Debugf("Publishing reading to %s: %s", topic, value)
	token := c.client.Publish(topic, 0, false, value)
	if token.Wait() && token.Error() != nil {
		return fmt.Errorf("failed to publish reading: %w", token.Error())
	}
	return nil
}

// PublishReadings publishes multiple readings to their respective topics
func (c *Client) PublishReadings(readings map[string]string) error {
	for topic, value := range readings {
		if err := c.PublishReading(topic, value); err != nil {
			logger.Warnf("Failed to publish reading to %s: %v", topic, err)
			// Continue with other readings even if one fails
		}
	}
	return nil
}

// IsConnected returns true if the MQTT client is connected
func (c *Client) IsConnected() bool {
	return c.client.IsConnected()
}
