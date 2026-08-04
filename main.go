package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/user00265/itron-go-mqtt/pkg/config"
	"github.com/user00265/itron-go-mqtt/pkg/discovery"
	"github.com/user00265/itron-go-mqtt/pkg/endpoint"
	"github.com/user00265/itron-go-mqtt/pkg/logger"
	"github.com/user00265/itron-go-mqtt/pkg/mqtt"
	"github.com/user00265/itron-go-mqtt/pkg/parser"
	"github.com/user00265/itron-go-mqtt/pkg/tls"
)

const (
	IntegrationName = "Xcel Itron 5"
	PollingRate     = 5 * time.Second
)

func main() {
	logger.Info("Starting Itron Go MQTT Bridge...")

	// Ensure global OpenSSL cleanup happens when main exits
	defer tls.CleanupOpenSSLGlobals()

	// Get certificate and key paths
	certPath, keyPath := getCertificatePathAndKey()
	logger.Infof("Using certificate: %s and key: %s", certPath, keyPath)

	// Discover or get meter IP and port
	meterIP, meterPort := getMeterConnection()
	logger.Infof("Connecting to meter at %s:%d", meterIP, meterPort)

	// Create SSL context and connect to meter
	sslCtx, sslConn, err := connectToMeter(certPath, keyPath, meterIP, meterPort)
	if err != nil {
		logger.Fatalf("Failed to connect to meter: %v", err)
	}
	defer tls.FreeSSLContext(sslCtx)
	defer tls.CloseSSLConnection(sslConn)

	// Get meter information
	meterInfo, err := getMeterInfo(sslConn, fmt.Sprintf("%s:%d", meterIP, meterPort))
	if err != nil {
		logger.Fatalf("Failed to get meter info: %v", err)
	}
	logger.Infof("Meter Info - LFDI: %s, SwVer: %s, MfID: %s", meterInfo.LFDI, meterInfo.SwVer, meterInfo.MfID) // Create device info for Home Assistant
	deviceInfo := &config.DeviceInfo{
		Device: config.Device{
			Identifiers: []string{meterInfo.LFDI},
			Name:        IntegrationName,
			Model:       meterInfo.MfID,
			SwVersion:   meterInfo.SwVer,
		},
	}

	// Create MQTT client
	mqttClient, err := mqtt.NewClient(IntegrationName, deviceInfo)
	if err != nil {
		logger.Fatalf("Failed to create MQTT client: %v", err)
	}
	defer mqttClient.Close()

	// Publish device configuration to Home Assistant
	if err := mqttClient.PublishDeviceConfig(); err != nil {
		logger.Warnf("Failed to publish device config: %v", err)
	}

	// Determine which endpoints configuration to use
	endpointsFile := getEndpointsFile(meterInfo.SwVer)
	logger.Infof("Using endpoints configuration: %s", endpointsFile)

	// Create endpoint manager
	baseURL := fmt.Sprintf("https://%s:%d", meterIP, meterPort)
	endpointManager := endpoint.NewManager(baseURL, sslConn, mqttClient, deviceInfo)

	// Load endpoints configuration
	if err := endpointManager.LoadEndpoints(endpointsFile); err != nil {
		logger.Fatalf("Failed to load endpoints: %v", err)
	}

	logger.Info("Starting continuous meter monitoring...")

	// Main monitoring loop
	ticker := time.NewTicker(PollingRate)
	defer ticker.Stop()

	for range ticker.C {
		if err := endpointManager.RunAll(); err != nil {
			logger.Errorf("Error during endpoint polling: %v", err)
		}
	}
}

// getCertificatePathAndKey returns certificate and key paths from environment or sensible defaults
func getCertificatePathAndKey() (string, string) {
	certEnv := os.Getenv("CERT_PATH")
	keyEnv := os.Getenv("KEY_PATH")

	// Default locations (container-friendly)
	defaultCert := "/opt/certs/cert.pem"
	defaultKey := "/opt/certs/key.pem"

	// If either ENV var is set, prefer those. If only one set, assume both are in same file.
	if certEnv != "" || keyEnv != "" {
		if certEnv == "" {
			certEnv = keyEnv
		}
		if keyEnv == "" {
			keyEnv = certEnv
		}
		return certEnv, keyEnv
	}

	// Try default container paths
	if _, err := os.Stat(defaultCert); err == nil {
		if _, err2 := os.Stat(defaultKey); err2 == nil {
			return defaultCert, defaultKey
		}
		// If key not present, assume cert contains both
		return defaultCert, defaultCert
	}

	logger.Fatal("Certificate file not found. Set CERT_PATH and/or KEY_PATH environment variables or place certificate in /opt/certs/cert.pem")
	return "", ""
}

// getMeterConnection gets meter IP and port from environment or discovery
func getMeterConnection() (string, int) {
	// Check environment variables first
	if meterIP := os.Getenv("METER_IP"); meterIP != "" {
		port := 8081
		if meterPort := os.Getenv("METER_PORT"); meterPort != "" {
			if p, err := fmt.Sscanf(meterPort, "%d", &port); err != nil || p != 1 {
				port = 8081
			}
		}
		logger.Infof("Using meter from environment variables: %s:%d (mDNS discovery disabled)", meterIP, port)
		return meterIP, port
	}

	// Try mDNS discovery
	logger.Info("Attempting mDNS discovery...")
	if meterInfo, err := discovery.DiscoverMeter(10 * time.Second); err == nil {
		logger.Infof("Discovered meter via mDNS: %s:%d", meterInfo.IPAddress, meterInfo.Port)
		return meterInfo.IPAddress, meterInfo.Port
	}

	// Fall back to simple discovery
	logger.Warn("mDNS discovery failed, trying common configurations...")
	if meterInfo := discovery.DiscoverMeterSimple(); meterInfo != nil {
		logger.Infof("Found meter at: %s:%d", meterInfo.IPAddress, meterInfo.Port)
		return meterInfo.IPAddress, meterInfo.Port
	}

	// Default fallback
	logger.Warn("No meter discovered, using default configuration")
	return "127.0.0.1", 8081
}

// connectToMeter creates SSL context and connects to the meter
func connectToMeter(certPath, keyPath, meterIP string, meterPort int) (tls.SSLContext, tls.SSLConnection, error) {
	ctx, err := tls.CreateSSLContext(certPath, keyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("error creating SSL context: %w", err)
	}

	conn, err := tls.ConnectToMeter(ctx, meterIP, meterPort)
	if err != nil {
		tls.FreeSSLContext(ctx)
		return nil, nil, fmt.Errorf("error connecting to meter: %w", err)
	}

	logger.Info("Successfully connected to meter via SSL")
	return ctx, conn, nil
}

// getMeterInfo queries the meter for device information
func getMeterInfo(conn tls.SSLConnection, host string) (*config.MeterInfo, error) {
	// Send HTTP GET request to /sdev/sdi endpoint
	requestPath := "/sdev/sdi"
	httpRequest := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: itron-go-mqtt/1.0\r\nAccept: */*\r\nConnection: keep-alive\r\n\r\n",
		requestPath, host)

	_, err := tls.WriteData(conn, []byte(httpRequest))
	if err != nil {
		return nil, fmt.Errorf("error writing HTTP request: %w", err)
	}

	// Read response
	response, err := readHTTPResponse(conn)
	if err != nil {
		return nil, fmt.Errorf("error reading HTTP response: %w", err)
	}

	// Parse XML response
	xmlParser := parser.NewXMLParser()
	meterInfo, err := xmlParser.ParseMeterInfo(response)
	if err != nil {
		return nil, fmt.Errorf("error parsing meter info: %w", err)
	}

	return meterInfo, nil
}

// getEndpointsFile determines which endpoints configuration file to use.
// Firmware-specific files are optional: the resource indices under /upt are
// assigned by the meter itself and can differ between versions, but if we
// don't ship a file for this version the default is better than nothing.
func getEndpointsFile(swVer string) string {
	const defaultEndpoints = "configs/endpoints_default.yaml"

	versioned := map[string]string{
		"3.2.39": "configs/endpoints_3_2_39.yaml",
	}

	file, ok := versioned[swVer]
	if !ok {
		return defaultEndpoints
	}

	if _, err := os.Stat(file); err != nil {
		logger.Warnf("No endpoints configuration shipped for SwVer %s (%s); falling back to %s. Reported values may be incorrect for this firmware.", swVer, file, defaultEndpoints)
		return defaultEndpoints
	}

	return file
}

// readHTTPResponse reads data from the SSL connection, parsing headers and content-length.
func readHTTPResponse(conn tls.SSLConnection) ([]byte, error) {
	var response []byte
	buffer := make([]byte, 4096)

	for {
		n, err := tls.ReadData(conn, buffer)
		if err != nil {
			if strings.Contains(err.Error(), "error reading data: 0") || strings.Contains(err.Error(), "error reading data: -1") {
				break // EOF or no more data
			}
			return nil, fmt.Errorf("SSL read error: %w", err)
		}
		if n == 0 {
			break // Connection closed
		}
		response = append(response, buffer[:n]...)

		// Check if we have a complete HTTP response
		responseStr := string(response)
		if isHTTPResponseComplete(responseStr) {
			break
		}
	}

	// Extract body from HTTP response
	return extractHTTPBody(response), nil
}

// isHTTPResponseComplete checks if we have received a complete HTTP response
func isHTTPResponseComplete(response string) bool {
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
	return len(response) > headerEndIndex+10
}

// extractHTTPBody extracts the XML body from HTTP response
func extractHTTPBody(response []byte) []byte {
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
