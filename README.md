# Remote Shell RPC

A distributed Remote Shell System that enables multiple clients to execute shell commands on a remote server using gRPC (Google Remote Procedure Call) framework in Go.

## Features

- **Multi-client Support**: Handle multiple concurrent client connections
- **Real-time Streaming**: Stream command output in real-time
- **Session Management**: Each client gets an isolated session with its own working directory
- **Interactive Shell**: User-friendly command-line interface
- **Graceful Shutdown**: Proper handling of shutdown signals
- **Configurable**: YAML-based configuration for both server and client
