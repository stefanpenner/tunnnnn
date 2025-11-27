package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"os/signal"

	"tunnnn/host"
	"tunnnn/packet"

	"github.com/cockroachdb/errors"
	"github.com/songgao/water"
	"golang.org/x/net/ipv4"
)

const (
	udpProtocol  = 17
	udpHeaderLen = 8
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

	// Configure the TUN interface with IP address using host networking commands
	// On macOS, TUN interfaces require a peer IP (10.0.0.2) even if not used
	if err := host.ConfigureInterface(ifce.Name(), "10.0.0.1", "10.0.0.2", "255.255.255.0"); err != nil {
		log.Fatalf("Failed to configure interface: %v", err)
	}

	// Add route so packets to 10.0.0.1 reach the TUN interface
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

	fmt.Println("UDP Echo Server ready on 10.0.0.1")
	fmt.Println("Test with: echo 'hello' | nc -u 10.0.0.1 8080")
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

	// Parse UDP header
	udpStart := ipHeader.Len
	if len(pkt) < udpStart+udpHeaderLen {
		return errors.New("packet too short for UDP header")
	}

	srcPort := binary.BigEndian.Uint16(pkt[udpStart : udpStart+2])
	dstPort := binary.BigEndian.Uint16(pkt[udpStart+2 : udpStart+4])
	udpLength := binary.BigEndian.Uint16(pkt[udpStart+4 : udpStart+6])

	if udpLength < udpHeaderLen {
		return errors.New("invalid UDP length")
	}

	// Extract UDP payload
	udpPayloadStart := udpStart + udpHeaderLen
	udpPayload := pkt[udpPayloadStart : udpStart+int(udpLength)]

	fmt.Printf("UDP packet: %d bytes from %s:%d to %s:%d\n", len(udpPayload), ipHeader.Src, srcPort, ipHeader.Dst, dstPort)

	// Build UDP echo reply (swap source and destination ports)
	// Reply should have: source port = original dest port, dest port = original source port
	udpReply := buildUDPPacket(dstPort, srcPort, udpPayload)

	// Build IP packet with UDP reply
	reply, err := packet.NewPacketBuilder().
		SetSourceIPNet(ipHeader.Dst). // Reply from the TUN interface IP
		SetDestinationIPNet(ipHeader.Src).
		SetProtocol(udpProtocol).
		SetTTL(64).
		SetID(uint16(ipHeader.ID)).
		SetPayload(udpReply).
		Build()
	if err != nil {
		return errors.Wrap(err, "failed to build reply packet")
	}

	fmt.Printf("Sending UDP echo reply from %s:%d to %s:%d\n",
		ipHeader.Dst, dstPort, ipHeader.Src, srcPort)
	if _, err := ifce.Write(reply); err != nil {
		return errors.Wrap(err, "failed to write reply")
	}
	fmt.Printf("Reply sent successfully\n")

	return nil
}

// buildUDPPacket constructs a UDP packet with the given source/destination ports and payload.
// The checksum is set to 0 (no checksum validation).
func buildUDPPacket(srcPort, dstPort uint16, payload []byte) []byte {
	udpLen := udpHeaderLen + len(payload)
	udpPacket := make([]byte, udpLen)

	// Source port
	binary.BigEndian.PutUint16(udpPacket[0:2], srcPort)
	// Destination port
	binary.BigEndian.PutUint16(udpPacket[2:4], dstPort)
	// Length
	binary.BigEndian.PutUint16(udpPacket[4:6], uint16(udpLen))
	// Checksum (set to 0 for simplicity)
	binary.BigEndian.PutUint16(udpPacket[6:8], 0)
	// Payload
	copy(udpPacket[8:], payload)

	return udpPacket
}
