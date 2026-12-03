package robot

import (
	"context"
	"fmt"
)

// RobotLimits are the traffic warning settings Robot keeps for an IP or
// subnet. Robot removes these fields on 12 January 2027; after that
// AccountAddress.Limits is nil.
type RobotLimits struct {
	Warnings bool
	// Robot's units: MB for hourly and daily, GB for monthly. 0 means unset.
	HourlyMB, DailyMB, MonthlyGB int
}

// AccountAddress is an IP or subnet on the account.
type AccountAddress struct {
	// Address is an IP ("192.0.2.1") or a subnet in prefix notation.
	Address      string
	Subnet       bool
	ServerNumber int
	Limits       *RobotLimits
}

type wireLimits struct {
	TrafficWarnings *bool `json:"traffic_warnings"`
	TrafficHourly   *int  `json:"traffic_hourly"`
	TrafficDaily    *int  `json:"traffic_daily"`
	TrafficMonthly  *int  `json:"traffic_monthly"`
}

func (w wireLimits) limits() *RobotLimits {
	if w.TrafficWarnings == nil && w.TrafficHourly == nil && w.TrafficDaily == nil && w.TrafficMonthly == nil {
		return nil
	}
	l := &RobotLimits{}
	if w.TrafficWarnings != nil {
		l.Warnings = *w.TrafficWarnings
	}
	if w.TrafficHourly != nil {
		l.HourlyMB = *w.TrafficHourly
	}
	if w.TrafficDaily != nil {
		l.DailyMB = *w.TrafficDaily
	}
	if w.TrafficMonthly != nil {
		l.MonthlyGB = *w.TrafficMonthly
	}
	return l
}

// Addresses lists all IPs and subnets of the account, IPs first, in the
// order Robot returns them.
func (c *Client) Addresses(ctx context.Context) ([]AccountAddress, error) {
	var ips []struct {
		IP struct {
			IP           string `json:"ip"`
			ServerNumber int    `json:"server_number"`
			wireLimits
		} `json:"ip"`
	}
	if err := c.get(ctx, "/ip", &ips); err != nil && !IsNotFound(err) {
		return nil, err
	}
	var subnets []struct {
		Subnet struct {
			IP           string  `json:"ip"`
			Mask         flexInt `json:"mask"`
			ServerNumber int     `json:"server_number"`
			wireLimits
		} `json:"subnet"`
	}
	if err := c.get(ctx, "/subnet", &subnets); err != nil && !IsNotFound(err) {
		return nil, err
	}

	out := make([]AccountAddress, 0, len(ips)+len(subnets))
	for _, w := range ips {
		out = append(out, AccountAddress{
			Address:      w.IP.IP,
			ServerNumber: w.IP.ServerNumber,
			Limits:       w.IP.limits(),
		})
	}
	for _, w := range subnets {
		out = append(out, AccountAddress{
			Address:      fmt.Sprintf("%s/%d", w.Subnet.IP, int(w.Subnet.Mask)),
			Subnet:       true,
			ServerNumber: w.Subnet.ServerNumber,
			Limits:       w.Subnet.limits(),
		})
	}
	return out, nil
}
