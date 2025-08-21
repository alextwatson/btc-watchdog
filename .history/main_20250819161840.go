package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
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
	w.Resize(fyne.NewSize(600, 400))

	// Entry for Bitcoin address
	entry := widget.NewEntry()
	entry.SetPlaceHolder("Paste Bitcoin address here...")

	// Button to start watching
	addBtn := widget.NewButton("Watch Address", func() {
		addr := entry.Text
		if addr != "" {
			mu.Lock()
			watched[addr] = ""
			mu.Unlock()
			log.Println("Now watching:", addr)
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

	// Layout: entry + button on top, list below
	content := container.NewBorder(
		container.NewVBox(entry, addBtn),
		nil, nil, nil,
		alertList,
	)

	w.SetContent(content)
	startPolling()
	w.ShowAndRun()
}
