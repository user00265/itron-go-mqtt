package discovery

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/miekg/dns"
)

// MeterInfo represents discovered meter information
type MeterInfo struct {
	IPAddress string
	Port      int
}

// DiscoverMeter discovers Itron meters on the network using mDNS
func DiscoverMeter(timeout time.Duration) (*MeterInfo, error) {
	// Create UDP connection to multicast DNS address
	conn, err := net.Dial("udp", "224.0.0.251:5353")
	if err != nil {
		return nil, fmt.Errorf("failed to connect to mDNS: %w", err)
	}
	defer conn.Close()

	// Create DNS client
	client := &dns.Client{
		Net:     "udp",
		Timeout: timeout,
	}

	// Query for _smartenergy._tcp.local service
	msg := &dns.Msg{}
	msg.SetQuestion("_smartenergy._tcp.local.", dns.TypePTR)
	msg.RecursionDesired = true

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Try multiple mDNS servers
	servers := []string{
		"224.0.0.251:5353",
		"239.255.255.250:1900", // UPnP fallback
	}

	for _, server := range servers {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("discovery timeout")
		default:
			resp, _, err := client.Exchange(msg, server)
			if err != nil {
				continue // Try next server
			}

			// Parse response for service information
			for _, answer := range resp.Answer {
				if ptr, ok := answer.(*dns.PTR); ok {
					// Found service, now query for SRV and A records
					if meterInfo := querySrvAndA(client, ptr.Ptr, server, ctx); meterInfo != nil {
						return meterInfo, nil
					}
				}
			}
		}
	}

	return nil, fmt.Errorf("no Itron meter found on network")
}

// querySrvAndA queries for SRV and A records to get IP and port
func querySrvAndA(client *dns.Client, serviceName, server string, ctx context.Context) *MeterInfo {
	// Query SRV record for port information
	srvMsg := &dns.Msg{}
	srvMsg.SetQuestion(serviceName, dns.TypeSRV)

	srvResp, _, err := client.Exchange(srvMsg, server)
	if err != nil {
		return nil
	}

	var port int
	var hostname string

	for _, answer := range srvResp.Answer {
		if srv, ok := answer.(*dns.SRV); ok {
			port = int(srv.Port)
			hostname = srv.Target
			break
		}
	}

	if port == 0 || hostname == "" {
		return nil
	}

	// Query A record for IP address
	aMsg := &dns.Msg{}
	aMsg.SetQuestion(hostname, dns.TypeA)

	aResp, _, err := client.Exchange(aMsg, server)
	if err != nil {
		return nil
	}

	for _, answer := range aResp.Answer {
		if a, ok := answer.(*dns.A); ok {
			return &MeterInfo{
				IPAddress: a.A.String(),
				Port:      port,
			}
		}
	}

	return nil
}

// DiscoverMeterSimple is a simplified discovery that tries common configurations
func DiscoverMeterSimple() *MeterInfo {
	// Common Itron meter configurations
	commonConfigs := []MeterInfo{
		{IPAddress: "192.168.1.100", Port: 8081},
		{IPAddress: "192.168.0.100", Port: 8081},
		{IPAddress: "10.0.0.100", Port: 8081},
	}

	for _, config := range commonConfigs {
		// Try to connect to each common configuration
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", config.IPAddress, config.Port), 5*time.Second)
		if err == nil {
			conn.Close()
			return &config
		}
	}

	return nil
}
