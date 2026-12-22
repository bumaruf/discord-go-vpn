// Command probe checks that one network namespace reaches another, for the end-to-end tests.
// Over TCP, "probe listen ADDR" answers one connection with "pong", and "probe dial ADDR" prints
// what it got. Over UDP, "probe hear ADDR" prints each datagram, and "probe shout ADDR TEXT"
// sends one, as a game looking for others on the LAN does.
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"time"
)

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 2 && args[0] == "listen":
		err = listen(args[1])
	case len(args) == 2 && args[0] == "dial":
		err = dial(args[1])
	case len(args) == 2 && args[0] == "hear":
		err = hear(args[1])
	case len(args) == 3 && args[0] == "shout":
		err = shout(args[1], args[2])
	default:
		fmt.Fprintln(os.Stderr, "usage: probe listen|dial|hear ADDR, or probe shout ADDR TEXT")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	fmt.Println("listening")
	c, err := ln.Accept()
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = fmt.Fprintln(c, "pong")
	return err
}

func dial(addr string) error {
	c, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err
	}
	fmt.Print(line)
	return nil
}

func hear(addr string) error {
	c, err := net.ListenPacket("udp4", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	fmt.Println("listening")
	buf := make([]byte, 1500)
	for {
		n, _, err := c.ReadFrom(buf)
		if err != nil {
			return err
		}
		fmt.Printf("heard %s\n", buf[:n])
	}
}

// shout doesn't connect its socket, as games don't: connecting picks a source address first, and
// the kernel then sends a broadcast through the interface that has it, whatever the routes say.
func shout(addr, text string) error {
	to, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return err
	}
	c, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.WriteTo([]byte(text), to)
	return err
}
