# Ping Echo Example

This example demonstrates how to create a TUN interface that responds to ICMP echo requests (ping).

## What it does

- Creates a TUN interface
- Configures it with IP address 10.0.0.1
- Listens for ICMP echo requests
- Responds with ICMP echo replies

## Usage

1. Build the example:
```bash
go build -o ping-echo ./example/ping-echo
```

2. Run with sudo/root privileges:
```bash
sudo ./ping-echo
```

3. In another terminal, ping the interface:
```bash
ping 10.0.0.1
```

## How it works

1. The program creates a TUN interface
2. It configures the interface with IP 10.0.0.1
3. It adds a route so packets to 10.0.0.1 are sent to the TUN interface
4. It reads packets from the TUN interface
5. For ICMP echo requests, it constructs a reply
6. It writes the reply back to the TUN interface

