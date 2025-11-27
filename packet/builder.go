package packet

import (
	"encoding/binary"
	"net"

	"github.com/cockroachdb/errors"
)

// PacketBuilder constructs IP packets from scratch in wire format for TUN interfaces.
// It uses the correct byte order and checksum calculation that TUN interfaces expect.
//
// Example usage:
//
//	builder := NewPacketBuilder().
//		SetSourceIP([4]byte{10, 0, 0, 1}).
//		SetDestinationIP([4]byte{10, 0, 0, 2}).
//		SetProtocol(1). // ICMP
//		SetTTL(64).
//		SetPayload(icmpBytes)
//	packet, err := builder.Build()
type PacketBuilder struct {
	version  byte
	ihl      byte // Internet Header Length (in 32-bit words, typically 5 for 20 bytes)
	tos      byte
	id       uint16
	flags    byte   // 3 bits
	fragOff  uint16 // 13 bits
	ttl      byte
	protocol byte
	srcIP    [4]byte
	dstIP    [4]byte
	payload  []byte
}

// NewPacketBuilder creates a new packet builder with sensible defaults.
func NewPacketBuilder() *PacketBuilder {
	return &PacketBuilder{
		version:  4,
		ihl:      5, // 20 bytes header (no options)
		tos:      0,
		id:       0,
		flags:    0, // No fragmentation
		fragOff:  0,
		ttl:      64,
		protocol: 1, // ICMP
	}
}

// SetSourceIP sets the source IP address.
func (pb *PacketBuilder) SetSourceIP(ip [4]byte) *PacketBuilder {
	pb.srcIP = ip
	return pb
}

// SetDestinationIP sets the destination IP address.
func (pb *PacketBuilder) SetDestinationIP(ip [4]byte) *PacketBuilder {
	pb.dstIP = ip
	return pb
}

// SetProtocol sets the IP protocol number (1=ICMP, 6=TCP, 17=UDP, etc.).
func (pb *PacketBuilder) SetProtocol(protocol byte) *PacketBuilder {
	pb.protocol = protocol
	return pb
}

// SetTTL sets the Time To Live field.
func (pb *PacketBuilder) SetTTL(ttl byte) *PacketBuilder {
	pb.ttl = ttl
	return pb
}

// SetID sets the Identification field.
func (pb *PacketBuilder) SetID(id uint16) *PacketBuilder {
	pb.id = id
	return pb
}

// SetTOS sets the Type of Service field.
func (pb *PacketBuilder) SetTOS(tos byte) *PacketBuilder {
	pb.tos = tos
	return pb
}

// SetPayload sets the IP payload (e.g., ICMP, TCP, UDP data).
// This method makes a defensive copy of the payload to prevent external modifications.
func (pb *PacketBuilder) SetPayload(payload []byte) *PacketBuilder {
	pb.payload = make([]byte, len(payload))
	copy(pb.payload, payload)
	return pb
}

// SetPayloadNoCopy sets the IP payload without copying.
// WARNING: The caller must not modify the payload slice after calling this method,
// as it will be used directly when building the packet.
// Use this for zero-copy scenarios where the payload won't be modified.
func (pb *PacketBuilder) SetPayloadNoCopy(payload []byte) *PacketBuilder {
	pb.payload = payload
	return pb
}

// SetSourceIPNet sets the source IP from a net.IP.
func (pb *PacketBuilder) SetSourceIPNet(ip net.IP) *PacketBuilder {
	if ipv4 := ip.To4(); ipv4 != nil {
		pb.srcIP = [4]byte{ipv4[0], ipv4[1], ipv4[2], ipv4[3]}
	}
	return pb
}

// SetDestinationIPNet sets the destination IP from a net.IP.
func (pb *PacketBuilder) SetDestinationIPNet(ip net.IP) *PacketBuilder {
	if ipv4 := ip.To4(); ipv4 != nil {
		pb.dstIP = [4]byte{ipv4[0], ipv4[1], ipv4[2], ipv4[3]}
	}
	return pb
}

// Build constructs the complete IP packet in wire format for TUN interfaces.
// It automatically calculates the total length and checksum.
func (pb *PacketBuilder) Build() ([]byte, error) {
	headerLen := int(pb.ihl) * 4 // IHL is in 32-bit words
	if headerLen < 20 {
		return nil, errors.New("header length must be at least 20 bytes")
	}

	totalLen := headerLen + len(pb.payload)
	if totalLen > 65535 {
		return nil, errors.New("total packet length exceeds maximum")
	}

	packet := make([]byte, totalLen)

	// Build IP header byte by byte in wire format (network byte order)
	// Byte 0: Version (4 bits) + IHL (4 bits)
	packet[0] = (pb.version << 4) | pb.ihl

	// Byte 1: Type of Service
	packet[1] = pb.tos

	// Bytes 2-3: Total Length (network byte order)
	binary.BigEndian.PutUint16(packet[2:4], uint16(totalLen))

	// Bytes 4-5: Identification (network byte order)
	binary.BigEndian.PutUint16(packet[4:6], pb.id)

	// Bytes 6-7: Flags (3 bits) + Fragment Offset (13 bits) (network byte order)
	flagsFragOff := (uint16(pb.flags) << 13) | (pb.fragOff & 0x1FFF)
	binary.BigEndian.PutUint16(packet[6:8], flagsFragOff)

	// Byte 8: Time To Live
	packet[8] = pb.ttl

	// Byte 9: Protocol
	packet[9] = pb.protocol

	// Bytes 10-11: Checksum (set to 0, calculate after)
	packet[10] = 0
	packet[11] = 0

	// Bytes 12-15: Source IP
	copy(packet[12:16], pb.srcIP[:])

	// Bytes 16-19: Destination IP
	copy(packet[16:20], pb.dstIP[:])

	// Calculate and set checksum
	checksum := calculateIPChecksum(packet[:headerLen])
	binary.BigEndian.PutUint16(packet[10:12], checksum)

	// Copy payload
	if len(pb.payload) > 0 {
		copy(packet[headerLen:], pb.payload)
	}

	return packet, nil
}

// calculateIPChecksum calculates the IP header checksum.
func calculateIPChecksum(header []byte) uint16 {
	var sum uint32
	for i := 0; i < len(header); i += 2 {
		if i+1 < len(header) {
			sum += uint32(header[i])<<8 | uint32(header[i+1])
		} else {
			sum += uint32(header[i]) << 8
		}
	}
	for sum>>16 != 0 {
		sum = (sum & 0xFFFF) + (sum >> 16)
	}
	return ^uint16(sum)
}
