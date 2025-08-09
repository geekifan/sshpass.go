package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Command  string
}

func parseArgs() (*Config, error) {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] [user@]hostname [command]\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Options:\n")
		fmt.Fprintf(os.Stderr, "  -p password  Provide password as argument (not recommended)\n")
		fmt.Fprintf(os.Stderr, "  -f file      Read password from file\n")
		fmt.Fprintf(os.Stderr, "  -e           Read password from environment variable SSHPASS\n")
		fmt.Fprintf(os.Stderr, "  -P port      Specify port number (default: 22)\n")
		fmt.Fprintf(os.Stderr, "  -h           Show this help message\n")
	}

	var (
		passwordFlag   = flag.String("p", "", "Provide password as argument")
		passwordFile   = flag.String("f", "", "Read password from file")
		envPassword    = flag.Bool("e", false, "Read password from environment variable SSHPASS")
		port           = flag.Int("P", 22, "Specify port number")
		showHelp       = flag.Bool("h", false, "Show help message")
	)

	flag.Parse()

	if *showHelp {
		flag.Usage()
		os.Exit(0)
	}

	args := flag.Args()
	if len(args) < 1 {
		return nil, fmt.Errorf("hostname is required")
	}

	var password string
	passwordSources := 0

	if *passwordFlag != "" {
		password = *passwordFlag
		passwordSources++
	}

	if *passwordFile != "" {
		if passwordSources > 0 {
			return nil, fmt.Errorf("only one password source can be specified")
		}
		content, err := os.ReadFile(*passwordFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read password file: %v", err)
		}
		password = strings.TrimSpace(string(content))
		passwordSources++
	}

	if *envPassword {
		if passwordSources > 0 {
			return nil, fmt.Errorf("only one password source can be specified")
		}
		password = os.Getenv("SSHPASS")
		if password == "" {
			return nil, fmt.Errorf("SSHPASS environment variable is not set")
		}
		passwordSources++
	}

	if passwordSources == 0 {
		return nil, fmt.Errorf("password source must be specified (use -p, -f, or -e)")
	}

	host := args[0]
	var user string
	if strings.Contains(host, "@") {
		parts := strings.SplitN(host, "@", 2)
		user = parts[0]
		host = parts[1]
	} else {
		user = os.Getenv("USER")
		if user == "" {
			user = "root"
		}
	}

	var command string
	if len(args) > 1 {
		command = strings.Join(args[1:], " ")
	}

	return &Config{
		Host:     host,
		Port:     *port,
		User:     user,
		Password: password,
		Command:  command,
	}, nil
}

func createSSHClient(config *Config) (*ssh.Client, error) {
	sshConfig := &ssh.ClientConfig{
		User: config.User,
		Auth: []ssh.AuthMethod{
			ssh.Password(config.Password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	address := fmt.Sprintf("%s:%d", config.Host, config.Port)
	client, err := ssh.Dial("tcp", address, sshConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to dial: %v", err)
	}

	return client, nil
}

func executeCommand(client *ssh.Client, command string) error {
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create session: %v", err)
	}
	defer session.Close()

	session.Stdout = os.Stdout
	session.Stderr = os.Stderr

	if err := session.Run(command); err != nil {
		return fmt.Errorf("command execution failed: %v", err)
	}

	return nil
}

func getTerminalSize() (width, height int, err error) {
	type winsize struct {
		Row    uint16
		Col    uint16
		Xpixel uint16
		Ypixel uint16
	}

	ws := &winsize{}
	retCode, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(syscall.Stdin),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(ws)),
	)

	if int(retCode) == -1 {
		return 80, 40, fmt.Errorf("failed to get terminal size: %v", errno)
	}

	return int(ws.Col), int(ws.Row), nil
}

func startInteractiveShell(client *ssh.Client) error {
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create session: %v", err)
	}
	defer session.Close()

	width, height, err := getTerminalSize()
	if err != nil {
		width, height = 80, 40
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
		ssh.VINTR:         3,
		ssh.VQUIT:         26,
		ssh.VSUSP:         26,
	}

	if err := session.RequestPty("xterm", height, width, modes); err != nil {
		return fmt.Errorf("request for pseudo-terminal failed: %v", err)
	}

	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return fmt.Errorf("failed to set terminal to raw mode: %v", err)
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	session.Stdout = os.Stdout
	session.Stderr = os.Stderr
	session.Stdin = os.Stdin

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGWINCH)
	go func() {
		for range sigChan {
			width, height, _ = getTerminalSize()
			session.WindowChange(height, width)
		}
	}()

	sigChan2 := make(chan os.Signal, 1)
	signal.Notify(sigChan2, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		for sig := range sigChan2 {
			if sig == syscall.SIGINT {
				session.Signal(ssh.SIGINT)
			} else if sig == syscall.SIGTERM {
				session.Close()
			}
		}
	}()

	if err := session.Shell(); err != nil {
		return fmt.Errorf("failed to start shell: %v", err)
	}

	if err := session.Wait(); err != nil {
		return fmt.Errorf("shell session failed: %v", err)
	}

	return nil
}

func main() {
	config, err := parseArgs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		flag.Usage()
		os.Exit(1)
	}

	client, err := createSSHClient(config)
	if err != nil {
		log.Fatalf("Failed to create SSH client: %v", err)
	}
	defer client.Close()

	if config.Command != "" {
		if err := executeCommand(client, config.Command); err != nil {
			log.Fatalf("Command execution failed: %v", err)
		}
	} else {
		if err := startInteractiveShell(client); err != nil {
			log.Fatalf("Interactive shell failed: %v", err)
		}
	}
}