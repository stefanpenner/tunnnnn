package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"

	"tunnnn/host"
	"tunnnn/packet"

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

	// Configure the TUN interface with IP addresses using host networking commands
	// Note: macOS ifconfig requires a peer IP for TUN interfaces, even if not used
	if err := host.ConfigureInterface(ifce.Name(), "10.0.0.1", "10.0.0.2", "255.255.255.0"); err != nil {
		log.Fatalf("Failed to configure interface: %v", err)
	}

	// Add route so packets to 10.0.0.1 reach the TUN interface
	// Note: When pinging 10.0.0.1 from the same machine, the OS will use 10.0.0.1
	// as the source IP because it's configured on the TUN interface. This is expected
	// behavior - the OS treats it as a "local" IP. To ping from your primary IP instead,
	// use: ping -S <your-primary-ip> 10.0.0.1, or ping from another machine.
	if err := host.AddRoute(ifce.Name(), "10.0.0.1"); err != nil {
		log.Fatalf("Failed to add route: %v", err)
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt)

	buf := make([]byte, 1500)
	go func() {
		<-sigChan
		os.Exit(0)
	}()

	fmt.Println("TUN interface ready. Ping 10.0.0.1 to test.")
	fmt.Println("Press Ctrl+C to exit.")

	for {
		n, err := ifce.Read(buf)
		if err != nil {
			log.Printf("Error reading: %v", err)
			continue
		}

		if err := handlePacket(ifce, buf[:n]); err != nil {
			log.Printf("Error handling packet: %v", err)
		}
	}
}

func handlePacket(ifce *water.Interface, pkt []byte) error {
	ipHeader, err := ipv4.ParseHeader(pkt)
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

	icmpPayload := pkt[ipHeader.Len:]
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

	reply, err := packet.NewPacketBuilder().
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
