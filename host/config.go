package host

import (
	"os/exec"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
)

// ConfigureInterface configures a network interface with the specified IP address.
// It retries with exponential backoff if the interface is not immediately available.
// This uses the host's ifconfig command to configure the interface.
//
// On macOS, TUN interfaces require a peer IP address even if not used. The peer IP
// is required by ifconfig's syntax for point-to-point interfaces.
//
// Parameters:
//   - ifName: The name of the network interface to configure (e.g., "tun0").
//   - localIP: The local IP address to assign to this interface (e.g., "10.0.0.1").
//   - peerIP: The peer IP address (required by macOS ifconfig, but may not be used).
//   - netmask: The network mask for the interface (e.g., "255.255.255.0").
func ConfigureInterface(ifName, localIP, peerIP, netmask string) error {
	maxRetries := 10
	for i := 0; i < maxRetries; i++ {
		if i > 0 {
			delay := time.Duration(50*(1<<uint(i-1))) * time.Millisecond
			if delay > 500*time.Millisecond {
				delay = 500 * time.Millisecond
			}
			time.Sleep(delay)
		}

		cmdCheck := exec.Command("ifconfig", ifName)
		if output, err := cmdCheck.CombinedOutput(); err != nil {
			if i == maxRetries-1 {
				return errors.Wrapf(err, "interface %s does not exist after %d attempts, output: %s", ifName, maxRetries, string(output))
			}
			continue
		}

		cmd := exec.Command("ifconfig", ifName, localIP, peerIP, "netmask", netmask, "up")
		if output, err := cmd.CombinedOutput(); err != nil {
			if i == maxRetries-1 {
				return errors.Wrapf(err, "failed to configure interface after %d attempts, output: %s", maxRetries, string(output))
			}
			continue
		}

		return nil
	}
	return errors.New("ifconfig failed: unexpected retry loop exit")
}

// AddRoute adds a route for the specified host through the given interface.
// On macOS, this uses the route command with -host and -interface flags.
func AddRoute(ifName, host string) error {
	cmd := exec.Command("route", "add", "-host", host, "-interface", ifName)
	if output, err := cmd.CombinedOutput(); err != nil {
		if !strings.Contains(string(output), "File exists") {
			return errors.Wrapf(err, "route add failed, output: %s", string(output))
		}
	}
	return nil
}

// AddRouteNet adds a network route through the given interface.
// On macOS, this uses the route command with -net and -interface flags.
func AddRouteNet(ifName, network, netmask string) error {
	cmd := exec.Command("route", "add", "-net", network, "-netmask", netmask, "-interface", ifName)
	if output, err := cmd.CombinedOutput(); err != nil {
		if !strings.Contains(string(output), "File exists") {
			return errors.Wrapf(err, "route add failed, output: %s", string(output))
		}
	}
	return nil
}
