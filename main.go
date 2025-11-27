package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"

	pkt "tunnnn/packet"

	"github.com/cockroachdb/errors"
	"github.com/songgao/water"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

func main() {

	config := water.Config{
		DeviceType: water.TUN,
	}

	ifce, err := water.New(config)
	if err != nil {
		log.Fatalf("Failed to create TUN interface: %v", err)
	}
	defer ifce.Close()

	if err := configureInterface(ifce.Name()); err != nil {
		log.Fatalf("Failed to configure interface: %v", err)
	}

	// Add route so packets to 10.0.0.1 reach the TUN interface
	// Note: When pinging 10.0.0.1 from the same machine, the OS will use 10.0.0.1
	// as the source IP because it's configured on the TUN interface. This is expected
	// behavior - the OS treats it as a "local" IP. To ping from your primary IP instead,
	// use: ping -S <your-primary-ip> 10.0.0.1, or ping from another machine.
	if err := addRoute(ifce.Name()); err != nil {
		log.Fatalf("Failed to add route: %v", err)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt)

	packet := make([]byte, 1500)
	go func() {
		<-sigChan
		os.Exit(0)
	}()

	for {

		n, err := ifce.Read(packet)
		if err != nil {
			log.Printf("Error reading: %v", err)
			continue
		}

		if err := handlePacket(ifce, packet[:n]); err != nil {
			log.Printf("Error handling packet: %v", err)
		}
	}
}

func configureInterface(ifName string) error {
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

		cmd := exec.Command("ifconfig", ifName, "10.0.0.1", "10.0.0.2", "netmask", "255.255.255.0", "up")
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

func addRoute(ifName string) error {
	// Route 10.0.0.1 through the TUN interface so pings reach it
	// Note: When pinging from the same machine, use: ping -S <your-main-ip> 10.0.0.1
	// to avoid the source IP being set to 10.0.0.1 (which would cause a loop)
	cmd := exec.Command("route", "add", "-host", "10.0.0.1", "-interface", ifName)
	if output, err := cmd.CombinedOutput(); err != nil {
		if !strings.Contains(string(output), "File exists") {
			return errors.Wrapf(err, "route add failed, output: %s", string(output))
		}
	}
	return nil
}

func handlePacket(ifce *water.Interface, packet []byte) error {
	ipHeader, err := ipv4.ParseHeader(packet)
	if err != nil {
		return errors.Wrap(err, "failed to parse IP header")
	}

	fmt.Printf("Reading packet... from %s to %s\n", ipHeader.Src, ipHeader.Dst)

	if ipHeader.Protocol != 1 {
		// For non-ICMP packets, ignore self-loops to prevent routing issues
		if ipHeader.Src.Equal(ipHeader.Dst) {
			log.Printf("Warning: non-ICMP packet from %s to itself (possible loop), ignoring\n", ipHeader.Src)
			return nil
		}
		return nil // Not ICMP, ignore
	}

	icmpPayload := packet[ipHeader.Len:]
	icmpMsg, err := icmp.ParseMessage(1, icmpPayload)
	if err != nil {
		return errors.Wrap(err, "failed to parse ICMP message")
	}

	echoReq, ok := icmpMsg.Body.(*icmp.Echo)
	if !ok || icmpMsg.Type != ipv4.ICMPTypeEcho {
		return nil // Not an echo request, ignore
	}

	echoReply := &icmp.Message{
		Type: ipv4.ICMPTypeEchoReply,
		Code: 0,
		Body: &icmp.Echo{
			ID:   echoReq.ID,
			Seq:  echoReq.Seq,
			Data: echoReq.Data,
		},
	}

	icmpBytes, err := echoReply.Marshal(nil)
	if err != nil {
		return errors.Wrap(err, "failed to marshal ICMP reply")
	}

	reply, err := pkt.NewPacketBuilder().
		// Reply from the TUN interface IP (10.0.0.1) to the original sender
		SetSourceIPNet(ipHeader.Dst). // Use the destination of the ping (10.0.0.1) as the reply source
		SetDestinationIPNet(ipHeader.Src).
		SetProtocol(1).
		SetTTL(64).
		SetID(uint16(ipHeader.ID)).
		SetPayload(icmpBytes).
		Build()
	if err != nil {
		return errors.Wrap(err, "failed to build reply packet")
	}

	fmt.Printf("Sending ICMP reply from %s to %s\n", ipHeader.Dst, ipHeader.Src)
	if _, err := ifce.Write(reply); err != nil {
		return errors.Wrap(err, "failed to write reply")
	}
	fmt.Printf("Reply sent successfully\n")

	return nil
}
