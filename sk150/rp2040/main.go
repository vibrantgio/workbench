//go:build tinygo

package main

import (
	"machine"
	"time"
)

const (
	devTX = machine.GP16
	devRX = machine.GP17
	dbgTX = machine.GP20
	dbgRX = machine.GP21
)

func main() {
	machine.LED.Configure(machine.PinConfig{Mode: machine.PinOutput})

	dbg := machine.UART1
	dbg.Configure(machine.UARTConfig{BaudRate: 115200, TX: dbgTX, RX: dbgRX})
	logTo = dbg
	logs("sk150 bridge starting")

	dev := machine.UART0
	dev.Configure(machine.UARTConfig{BaudRate: defaultBaud, TX: devTX, RX: devRX})
	l := newLink(dev, dev.SetBaudRate)
	l.busy = machine.LED.Set

	// The SK150 powers this board, so it is usually still booting its own
	// UART here.
	time.Sleep(300 * time.Millisecond)
	l.Probe()

	p := newProxy(machine.Serial, l)
	for {
		if !p.step() {
			time.Sleep(pollSleep)
		}
	}
}
