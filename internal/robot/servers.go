package robot

import (
	"context"
	"fmt"
	"strconv"
)

// Server is a Hetzner dedicated server.
type Server struct {
	Number   int
	Name     string
	Product  string
	DC       string
	IPv4     string
	IPv6Net  string
	Status   string
	Canceled bool
	// CancellationDate is the day the server ends (YYYY-MM-DD); empty unless Canceled.
	CancellationDate string
	IPs              []string
	Subnets          []Subnet
}

// Subnet is a network assigned to a server, e.g. an IPv6 /64.
type Subnet struct {
	IP   string
	Mask int
}

// String returns the subnet in prefix notation, as /traffic reports it.
func (s Subnet) String() string { return fmt.Sprintf("%s/%d", s.IP, s.Mask) }

type wireServer struct {
	ServerIP      string   `json:"server_ip"`
	ServerIPv6Net string   `json:"server_ipv6_net"`
	ServerNumber  int      `json:"server_number"`
	ServerName    string   `json:"server_name"`
	Product       string   `json:"product"`
	DC            string   `json:"dc"`
	Status        string   `json:"status"`
	Cancelled     bool     `json:"cancelled"`
	IP            []string `json:"ip"`
	Subnet        []struct {
		IP string `json:"ip"`
		// /server returns the mask as a string, /subnet as a number.
		Mask flexInt `json:"mask"`
	} `json:"subnet"`
}

// flexInt decodes a JSON number or a numeric string.
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := string(b)
	if len(s) >= 2 && s[0] == '"' {
		s = s[1 : len(s)-1]
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("not an integer: %s", b)
	}
	*f = flexInt(n)
	return nil
}

// ServerNames maps each server's number to its name, in one request.
func (c *Client) ServerNames(ctx context.Context) (map[int]string, error) {
	wire, err := c.listServers(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[int]string, len(wire))
	for _, w := range wire {
		names[w.Server.ServerNumber] = w.Server.ServerName
	}
	return names, nil
}

type wireServerItem struct {
	Server wireServer `json:"server"`
}

func (c *Client) listServers(ctx context.Context) ([]wireServerItem, error) {
	var wire []wireServerItem
	if err := c.get(ctx, "/server", &wire); err != nil {
		if IsNotFound(err) {
			return nil, nil // Robot answers 404 when the account has no servers.
		}
		return nil, err
	}
	return wire, nil
}

// Servers lists all servers of the account. For cancelled servers it also
// looks up the cancellation date (one extra request per cancelled server).
func (c *Client) Servers(ctx context.Context) ([]Server, error) {
	wire, err := c.listServers(ctx)
	if err != nil {
		return nil, err
	}
	servers := make([]Server, 0, len(wire))
	for _, w := range wire {
		s := Server{
			Number:   w.Server.ServerNumber,
			Name:     w.Server.ServerName,
			Product:  w.Server.Product,
			DC:       w.Server.DC,
			IPv4:     w.Server.ServerIP,
			IPv6Net:  w.Server.ServerIPv6Net,
			Status:   w.Server.Status,
			Canceled: w.Server.Cancelled,
			IPs:      w.Server.IP,
		}
		for _, sn := range w.Server.Subnet {
			s.Subnets = append(s.Subnets, Subnet{IP: sn.IP, Mask: int(sn.Mask)})
		}
		if s.Canceled {
			date, err := c.cancellationDate(ctx, s.Number)
			if err != nil {
				return nil, err
			}
			s.CancellationDate = date
		}
		servers = append(servers, s)
	}
	return servers, nil
}

func (c *Client) cancellationDate(ctx context.Context, number int) (string, error) {
	var wire struct {
		Cancellation struct {
			CancellationDate string `json:"cancellation_date"`
		} `json:"cancellation"`
	}
	if err := c.get(ctx, fmt.Sprintf("/server/%d/cancellation", number), &wire); err != nil {
		return "", fmt.Errorf("looking up cancellation of server %d: %w", number, err)
	}
	return wire.Cancellation.CancellationDate, nil
}
