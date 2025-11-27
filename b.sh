#!/bin/bash
set -e

# Build and run examples
# Usage: ./b.sh examples <example-name>

if [ "$1" != "examples" ]; then
    echo "Usage: $0 examples <example-name>"
    exit 1
fi

EXAMPLE_NAME="$2"
if [ -z "$EXAMPLE_NAME" ]; then
    echo "Error: example name required"
    echo "Usage: $0 examples <example-name>"
    exit 1
fi

EXAMPLE_PATH="./example/$EXAMPLE_NAME"
if [ ! -d "$EXAMPLE_PATH" ]; then
    echo "Error: example directory not found: $EXAMPLE_PATH"
    exit 1
fi

# Create temporary file for binary
TMP_BINARY=$(mktemp)
trap "rm -f $TMP_BINARY" EXIT

echo "Building $EXAMPLE_NAME..."
go build -o "$TMP_BINARY" "$EXAMPLE_PATH"

# Examples that require sudo (for TUN interfaces, etc.)
SUDO_EXAMPLES="ping-echo udp-echo"

if echo "$SUDO_EXAMPLES" | grep -qw "$EXAMPLE_NAME"; then
    echo "Running $EXAMPLE_NAME (requires sudo for TUN interface)..."
    exec sudo "$TMP_BINARY"
else
    echo "Running $EXAMPLE_NAME..."
    exec "$TMP_BINARY"
fi

