package auth

import "testing"

// The sign-up limits count an IPv4 address alone and an IPv6 address by
// its /64, the block one home line or server gets (review note 79).
func TestLimitNetwork(t *testing.T) {
	for _, c := range []struct{ ip, want string }{
		{"203.0.113.9", "203.0.113.9"},
		{"::ffff:203.0.113.9", "203.0.113.9"}, // IPv4 written as IPv6 is the same address
		{"2001:db8:5:6:abcd::9", "2001:db8:5:6::/64"},
		{"2001:db8:5:6::1", "2001:db8:5:6::/64"},
		{"2001:db8:5:7::1", "2001:db8:5:7::/64"},
		{"fe80::1%eth0", "fe80::/64"},
		{"not an address", "not an address"},
	} {
		if got := limitNetwork(c.ip); got != c.want {
			t.Errorf("limitNetwork(%q) = %q, want %q", c.ip, got, c.want)
		}
	}
}
