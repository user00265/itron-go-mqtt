package parser

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"

	"github.com/user00265/itron-go-mqtt/pkg/config"
)

const (
	// IEEE2030Namespace is the standard namespace for IEEE 2030.5
	IEEE2030Namespace = "urn:ieee:std:2030.5:ns"
)

// XMLParser handles parsing of IEEE 2030.5 XML responses
type XMLParser struct {
	namespace string
}

// NewXMLParser creates a new XML parser with the IEEE 2030.5 namespace
func NewXMLParser() *XMLParser {
	return &XMLParser{
		namespace: IEEE2030Namespace,
	}
}

// ParseMeterInfo parses the /sdev/sdi endpoint response to extract meter information
func (p *XMLParser) ParseMeterInfo(xmlData []byte) (*config.MeterInfo, error) {
	// Create a generic structure to handle unknown XML structure
	var doc map[string]interface{}

	// First, try to parse as a simple structure
	if err := xml.Unmarshal(xmlData, &doc); err != nil {
		// If that fails, try manual parsing
		return p.parseWithRegex(string(xmlData))
	}

	// Extract values from the parsed structure
	info := &config.MeterInfo{}

	if lfdi := p.extractValue(doc, "lFDI"); lfdi != "" {
		info.LFDI = lfdi
	}
	if swVer := p.extractValue(doc, "swVer"); swVer != "" {
		info.SwVer = swVer
	}
	if mfID := p.extractValue(doc, "mfID"); mfID != "" {
		info.MfID = mfID
	}

	return info, nil
}

// parseWithRegex is a fallback method using regex to extract values
func (p *XMLParser) parseWithRegex(xmlData string) (*config.MeterInfo, error) {
	info := &config.MeterInfo{}

	// Define patterns for each field
	patterns := map[string]*regexp.Regexp{
		"lFDI":  regexp.MustCompile(`<[^:]*:?lFDI[^>]*>([^<]+)</[^:]*:?lFDI>`),
		"swVer": regexp.MustCompile(`<[^:]*:?swVer[^>]*>([^<]+)</[^:]*:?swVer>`),
		"mfID":  regexp.MustCompile(`<[^:]*:?mfID[^>]*>([^<]+)</[^:]*:?mfID>`),
	}

	// Extract values using regex
	for field, pattern := range patterns {
		matches := pattern.FindStringSubmatch(xmlData)
		if len(matches) > 1 {
			switch field {
			case "lFDI":
				info.LFDI = strings.TrimSpace(matches[1])
			case "swVer":
				info.SwVer = strings.TrimSpace(matches[1])
			case "mfID":
				info.MfID = strings.TrimSpace(matches[1])
			}
		}
	}

	return info, nil
}

// extractValue recursively searches for a value in a nested map structure
func (p *XMLParser) extractValue(data interface{}, key string) string {
	switch v := data.(type) {
	case map[string]interface{}:
		// Try direct key lookup
		if val, exists := v[key]; exists {
			if str, ok := val.(string); ok {
				return str
			}
		}

		// Try with namespace prefix
		namespacedKey := fmt.Sprintf("{%s}%s", p.namespace, key)
		if val, exists := v[namespacedKey]; exists {
			if str, ok := val.(string); ok {
				return str
			}
		}

		// Recursively search in nested maps
		for _, val := range v {
			if result := p.extractValue(val, key); result != "" {
				return result
			}
		}
	case []interface{}:
		// Search in arrays
		for _, item := range v {
			if result := p.extractValue(item, key); result != "" {
				return result
			}
		}
	}

	return ""
}

// ParseReading parses XML response for meter reading data
func (p *XMLParser) ParseReading(xmlData []byte, tags map[string]interface{}) (map[string]string, error) {
	readings := make(map[string]string)
	xmlStr := string(xmlData)

	// Parse based on the tags configuration
	for tagKey, tagConfig := range tags {
		switch v := tagConfig.(type) {
		case map[string]interface{}:
			// Simple tag with configuration
			if value := p.extractXMLValue(xmlStr, tagKey); value != "" {
				readings[tagKey] = value
			}
		case []interface{}:
			// Array of nested tags (like timePeriod)
			for _, item := range v {
				if itemMap, ok := item.(map[string]interface{}); ok {
					for nestedKey := range itemMap {
						fullKey := tagKey + nestedKey
						if value := p.extractXMLValue(xmlStr, nestedKey); value != "" {
							readings[fullKey] = value
						}
					}
				}
			}
		}
	}

	return readings, nil
}

// extractXMLValue extracts a specific XML value using regex
func (p *XMLParser) extractXMLValue(xmlData, tagName string) string {
	// Try with and without namespace
	patterns := []*regexp.Regexp{
		regexp.MustCompile(fmt.Sprintf(`<[^:]*:?%s[^>]*>([^<]+)</[^:]*:?%s>`, tagName, tagName)),
		regexp.MustCompile(fmt.Sprintf(`<%s>([^<]+)</%s>`, tagName, tagName)),
	}

	for _, p := range patterns {
		matches := p.FindStringSubmatch(xmlData)
		if len(matches) > 1 {
			return strings.TrimSpace(matches[1])
		}
	}

	return ""
}

// ValidateXMLStructure checks if the XML is valid IEEE 2030.5 format
func (p *XMLParser) ValidateXMLStructure(xmlData []byte) error {
	// Basic XML validation
	var temp interface{}
	if err := xml.Unmarshal(xmlData, &temp); err != nil {
		return fmt.Errorf("invalid XML structure: %w", err)
	}

	// Check for IEEE 2030.5 namespace
	xmlStr := string(xmlData)
	if !strings.Contains(xmlStr, IEEE2030Namespace) && !strings.Contains(xmlStr, "2030.5") {
		return fmt.Errorf("XML does not appear to be IEEE 2030.5 format")
	}

	return nil
}
