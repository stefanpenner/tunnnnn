# UDP Echo Server Example

This example demonstrates how to create a TUN interface that responds to UDP packets by echoing them back to the sender.

## What it does

- Creates a TUN interface
- Configures it with IP address 10.0.0.1
- Listens for UDP packets on any port
- Responds by echoing the UDP payload back with swapped source/destination ports

## Usage

1. Build the example:
```bash
go build -o udp-echo ./example/udp-echo
```

2. Run with sudo/root privileges:
```bash
sudo ./udp-echo
```

3. In another terminal, send UDP packets to test:
```bash
# Using netcat (nc)
echo "hello" | nc -u 10.0.0.1 8080

# Or using socat
echo "hello" | socat - UDP:10.0.0.1:8080
```

## How it works

1. The program creates a TUN interface
2. It configures the interface with IP 10.0.0.1
3. It adds a route so packets to 10.0.0.1 are sent to the TUN interface
4. It reads packets from the TUN interface
5. For UDP packets, it:
   - Parses the UDP header to extract source/destination ports and payload
   - Constructs a UDP reply packet with swapped ports
   - Builds an IP packet containing the UDP reply
   - Writes the reply back to the TUN interface

## Learning points

- **UDP Header Structure**: UDP headers are 8 bytes containing:
  - Source port (2 bytes)
  - Destination port (2 bytes)
  - Length (2 bytes)
  - Checksum (2 bytes)
- **Protocol 17**: UDP uses IP protocol number 17
- **Port-based Communication**: Unlike ICMP, UDP uses ports to distinguish different services
- **Packet Construction**: Building UDP packets requires constructing both the UDP header and the IP header

## Next steps

After understanding this example, you could:
- Add UDP checksum calculation
- Filter packets by destination port (e.g., only respond on port 8080)
- Implement a simple UDP-based service (like a DNS server or time server)
- Move on to TCP packet handling (more complex due to connection state)

