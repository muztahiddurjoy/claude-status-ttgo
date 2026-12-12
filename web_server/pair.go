package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
)

var errNoWiFi = errors.New("the board did not join the network: check the name and password, then pair again (USB works meanwhile)")

// pairing links one board: it stores the USB port and, optionally, gives the
// board its Wi-Fi credentials and a token. Both travel over the USB cable only.
type pairing struct {
	path string
	port *serialPort
	info BoardInfo
}

func beginPairing(path string) (*pairing, error) {
	// A running daemon has the port open. Without a daemon this fails, which is fine.
	_ = callDaemon("POST", "/api/release", nil, nil)
	port, err := openSerial(path)
	if err != nil {
		return nil, err
	}
	info, err := port.hello(8)
	if err != nil {
		port.Close()
		return nil, err
	}
	return &pairing{path: path, port: port, info: info}, nil
}

// finish sends the credentials and waits until the board is on the network.
// An empty name pairs over USB only.
func (p *pairing) finish(ssid, password string) (Device, error) {
	dev := Device{Port: p.path}
	msg := map[string]string{"cmd": "pair", "ssid": ssid}
	if ssid != "" {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return dev, err
		}
		dev.Host, dev.Token = p.info.Host+".local", hex.EncodeToString(token)
		msg["pass"], msg["token"] = password, dev.Token
	}
	if _, err := p.port.ask(msg, 5*time.Second); err != nil {
		return dev, err
	}
	if ssid == "" {
		return dev, dev.save()
	}
	for i := 0; i < 20; i++ {
		time.Sleep(time.Second)
		if r, err := p.port.hello(1); err == nil && r.IP != "" {
			dev.IP = r.IP
			return dev, dev.save()
		}
	}
	if err := dev.save(); err != nil {
		return dev, err
	}
	return dev, errNoWiFi
}

// close returns the port to the daemon.
func (p *pairing) close() {
	p.port.Close()
	_ = callDaemon("POST", "/api/resume", nil, nil)
}

func runPair(args []string) error {
	flags := flag.NewFlagSet("pair", flag.ContinueOnError)
	portFlag := flags.String("port", "", "serial port (default: the only one found)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	path, err := choosePort(*portFlag)
	if err != nil {
		return err
	}
	fmt.Println("Port:", path)
	p, err := beginPairing(path)
	if err != nil {
		return err
	}
	defer p.close()
	fmt.Printf("Found %s, firmware %s\n\n", p.info.Host, p.info.FW)

	in := bufio.NewReader(os.Stdin)
	ssid, err := prompt(in, "Wi-Fi name, 2.4 GHz only (empty for USB only): ")
	if err != nil {
		return err
	}
	password := ""
	if ssid != "" {
		if password, err = promptSecret(in, "Wi-Fi password: "); err != nil {
			return err
		}
		fmt.Println("Waiting for Wi-Fi, up to 20 seconds")
	}
	dev, err := p.finish(ssid, password)
	if err != nil {
		return err
	}
	if dev.Host == "" {
		fmt.Println("Paired over USB.")
	} else {
		fmt.Printf("Paired. The board is %s (%s).\n", dev.Host, dev.IP)
	}
	return nil
}

func choosePort(requested string) (string, error) {
	if requested != "" {
		return requested, nil
	}
	ports, err := listPorts()
	if err != nil {
		return "", err
	}
	switch len(ports) {
	case 0:
		return "", errors.New("no USB serial device found: plug in the board with a data cable")
	case 1:
		return ports[0], nil
	}
	return "", fmt.Errorf("several serial devices found, choose one with --port:\n  %s", strings.Join(ports, "\n  "))
}

func prompt(in *bufio.Reader, label string) (string, error) {
	fmt.Print(label)
	line, err := in.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func promptSecret(in *bufio.Reader, label string) (string, error) {
	if !term.IsTerminal(os.Stdin.Fd()) {
		return prompt(in, label)
	}
	fmt.Print(label)
	secret, err := term.ReadPassword(os.Stdin.Fd())
	fmt.Println()
	return string(secret), err
}
