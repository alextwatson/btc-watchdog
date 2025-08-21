package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// Data structures
type Alert struct {
	Address string
	TxID    string
	Time    time.Time
}

var (
	watched   = make(map[string]string) // address -> last seen txid
	alerts    = []Alert{}
	mu        sync.Mutex
	alertList *widget.List
	statusLbl *widget.Label
)

// Poll one address from mempool.space
func pollAddress(addr string) {
	url := fmt.Sprintf("https://mempool.space/api/address/%s/txs", addr)
	resp, err := http.Get(url)
	if err != nil {
		log.Println("poll error:", err)
		return
	}
	defer resp.Body.Close()

	body, _ := ioutil.ReadAll(resp.Body)
	var txs []map[string]interface{}
	if err := json.Unmarshal(body, &txs); err != nil {
		log.Println("unmarshal error:", err)
		return
	}

	if len(txs) > 0 {
		txid := txs[0]["txid"].(string)

		mu.Lock()
		last := watched[addr]
		if last != txid {
			alert := Alert{
				Address: addr,
				TxID:    txid,
				Time:    time.Now(),
			}
			alerts = append(alerts, alert)
			watched[addr] = txid
			log.Printf("🚨 ALERT: %s new tx %s\n", addr, txid)

			// refresh UI
			if alertList != nil {
				alertList.Refresh()
			}
		}
		mu.Unlock()
	}
}

// Background polling loop
func startPolling() {
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		for range ticker.C {
			mu.Lock()
			addrs := make([]string, 0, len(watched))
			for addr := range watched {
				addrs = append(addrs, addr)
			}
			mu.Unlock()

			for _, addr := range addrs {
				pollAddress(addr)
			}
		}
	}()
}

func main() {
	a := app.New()
	w := a.NewWindow("Bitcoin Transaction Watchdog")
	w.Resize(fyne.NewSize(600, 420))

	// Entry for Bitcoin address
	entry := widget.NewEntry()
	entry.SetPlaceHolder("Paste Bitcoin address here...")

	// Status label
	statusLbl = widget.NewLabel("Enter an address and click Watch to begin monitoring.")

	// Button to start watching
	var addBtn *widget.Button
	addBtn = widget.NewButton("Watch Descriptor", func() {
		desc := entry.Text
		if desc != "" {
			if strings.HasPrefix(input, "bc1") || strings.HasPrefix(input, "1") || strings.HasPrefix(input, "3") {
				fmt.Println("Looks like a Bitcoin address")
			} else if strings.Contains(input, "xpub") || strings.Contains(input, "tpub") {
				fmt.Println("Looks like a descriptor/xpub")
			} else {
				fmt.Println("Unknown input")
			}
			addrs, err := deriveAddresses(desc, 0, 2) // derive first 3 addresses
			if err != nil {
				statusLbl.SetText(fmt.Sprintf("Error: %v", err))
				return
			}

			mu.Lock()
			for _, addr := range addrs {
				watched[addr] = ""
				log.Println("Now watching derived address:", addr)
			}
			mu.Unlock()

			addBtn.SetText("Watching")
			addBtn.Disable()
			statusLbl.SetText(fmt.Sprintf("Now monitoring descriptor.\nDerived addresses: %v", addrs))
		} else {
			statusLbl.SetText("Please enter a valid descriptor or address.")
		}
	})

	// Alerts list widget
	alertList = widget.NewList(
		func() int {
			mu.Lock()
			defer mu.Unlock()
			return len(alerts)
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("template")
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			mu.Lock()
			defer mu.Unlock()
			if i < len(alerts) {
				alert := alerts[i]
				o.(*widget.Label).SetText(
					fmt.Sprintf("%s → %s (%s)", alert.Address, alert.TxID[:8], alert.Time.Format("15:04:05")),
				)
			}
		},
	)

	// Layout: entry + button + status on top, list below
	topBox := container.NewVBox(entry, addBtn, statusLbl)
	content := container.NewBorder(topBox, nil, nil, nil, alertList)

	w.SetContent(content)
	startPolling()
	w.ShowAndRun()
}

func deriveAddresses(descriptor string, start, end int) ([]string, error) {
	// Example: bitcoin-cli deriveaddresses "desc" "[0,2]"
	rangeArg := fmt.Sprintf("[%d,%d]", start, end)
	cmd := exec.Command("bitcoin-cli", "deriveaddresses", descriptor, rangeArg)

	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var addrs []string
	if err := json.Unmarshal(out, &addrs); err != nil {
		return nil, err
	}
	return addrs, nil
}
