// Command pairtrader plays a twvault game with the pair-trading bot,
// through the event stream files:
//
//	twvault --mode 1.03d --events ev.jsonl --events-in in.jsonl &
//	pairtrader ev.jsonl in.jsonl
//
// Start it once the game is running (ev.jsonl is read from the top).
package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/mrdon/twvault/examples/pairtrader"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: pairtrader EVENTS IN")
		os.Exit(2)
	}
	ev, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	in, err := os.OpenFile(os.Args[2], os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	bot := &pairtrader.Bot{Ship: "Hauler", Rounds: 2, Logf: log.Printf}
	err = bot.Run(follow{ev}, func(line []byte) {
		in.Write(append(line, '\n'))
	})
	if err != nil {
		log.Fatal(err)
	}
}

// follow reads a file like tail -f: at its end it waits for more.
type follow struct{ f *os.File }

func (r follow) Read(p []byte) (int, error) {
	for {
		n, err := r.f.Read(p)
		if n > 0 || err != io.EOF {
			return n, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}
