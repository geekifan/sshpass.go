# sshpass (Go Implementation)

A pure Go implementation of sshpass that provides password-based SSH authentication without depending on external programs.

## Features

- 🔐 Password-based SSH authentication
- 📄 Multiple password input methods
- 🖥️ Adaptive terminal size with dynamic resizing
- ⌨️ Full keyboard support (Tab, Ctrl+C, etc.)
- 🚫 No external dependencies except Go standard library

## Installation

```bash
go build -o sshpass main.go
```

## Usage

### Basic Syntax

```bash
./sshpass [options] [user@]hostname [command]
```

### Password Options

- `-p password`  Provide password as argument (not recommended)
- `-f file`      Read password from file
- `-e`           Read password from environment variable `SSHPASS`

### Other Options

- `-P port`      Specify port number (default: 22)
- `-h`           Show help message

### Examples

#### Interactive Shell
```bash
# Using password argument
./sshpass -p "mysecret" user@hostname

# Using password file
./sshpass -f ~/.ssh/pass.txt user@hostname

# Using environment variable
export SSHPASS="mysecret"
./sshpass -e user@hostname
```

#### Execute Remote Command
```bash
./sshpass -p "mysecret" user@hostname "ls -la"
./sshpass -f ~/.ssh/pass.txt root@192.168.1.100 "apt update"
```

#### Specify Port
```bash
./sshpass -p "mysecret" user@hostname -P 2222
```

## Security Notes

⚠️ **Security Warning**: This tool stores and transmits passwords in plaintext. Use with caution.

- Avoid using `-p` option as passwords may be visible in process lists and shell history
- Use `-f` option with properly secured files (chmod 600)
- Consider using SSH keys instead of password authentication when possible

## Features Details

### Terminal Support
- Automatically detects terminal size
- Dynamic terminal resizing support
- Full keyboard input handling (Tab completion, Ctrl+C, etc.)
- Proper signal forwarding to remote session

### Error Handling
- Clear error messages for connection failures
- Graceful handling of authentication failures
- Terminal state restoration on exit

## Building

```bash
# Build for current platform
go build -o sshpass main.go

# Build with optimization
go build -ldflags="-s -w" -o sshpass main.go
```

## Requirements

- Go 1.21 or higher
- Standard Go libraries only

## License

This project is open source and available under the MIT License.