package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runPair links one board: it stores the USB port and, optionally, gives the
// board its Wi-Fi credentials and a token. Both travel over the USB cable only.
func runPair(args []string) error {
	flags := flag.NewFlagSet("pair", flag.ContinueOnError)
	portFlag := flags.String("port", "", "serial port (default: the only one in /dev/serial/by-id)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	path, err := choosePort(*portFlag)
	if err != nil {
		return err
	}
	fmt.Println("Port:", path)
	port, err := openSerial(path)
	if err != nil {
		return err
	}
	defer port.Close()
	hello, err := port.hello(8)
	if err != nil {
		return err
	}
	fmt.Printf("Found %s, firmware %s\n\n", hello.Host, hello.FW)

	in := bufio.NewReader(os.Stdin)
	ssid, err := prompt(in, "Wi-Fi name, 2.4 GHz only (empty for USB only): ")
	if err != nil {
		return err
	}
	dev := Device{Port: path}
	msg := map[string]string{"cmd": "pair", "ssid": ssid}
	if ssid != "" {
		pass, err := promptSecret(in, "Wi-Fi password: ")
		if err != nil {
			return err
		}
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return err
		}
		dev.Host, dev.Token = hello.Host+".local", hex.EncodeToString(token)
		msg["pass"], msg["token"] = pass, dev.Token
	}
	if _, err := port.ask(msg, 5*time.Second); err != nil {
		return err
	}
	if err := dev.save(); err != nil {
		return err
	}
	if ssid == "" {
		fmt.Println("Paired over USB.")
		return nil
	}

	fmt.Print("Waiting for Wi-Fi ")
	for i := 0; i < 20; i++ {
		time.Sleep(time.Second)
		fmt.Print(".")
		if r, err := port.hello(1); err == nil && r.IP != "" {
			fmt.Printf("\nPaired. The board is %s (%s).\n", dev.Host, r.IP)
			return nil
		}
	}
	fmt.Println()
	return errors.New("the board did not join the network: check the name and password, and run pair again (USB works meanwhile)")
}

func choosePort(requested string) (string, error) {
	if requested != "" {
		return requested, nil
	}
	ports, err := filepath.Glob("/dev/serial/by-id/*")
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
	stty := func(arg string) error {
		cmd := exec.Command("stty", arg)
		cmd.Stdin = os.Stdin
		return cmd.Run()
	}
	if stty("-echo") == nil {
		defer func() {
			_ = stty("echo")
			fmt.Println()
		}()
	}
	return prompt(in, label)
}
