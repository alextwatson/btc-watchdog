package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"sync"
	"time"
)

// Data structures
type WatchRequest struct {
	Address string `json:"address"`
}

type Alert struct {
	Address string `json:"address"`
	TxID    string `json:"txid"`
	Time    time.Time `json:"time"`
}

var (
	watched = make(map[string]string) // address -> lastSeenTxID
	alerts  = []Alert{}
	mu       sync.Mutex
)

// Polling function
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
			// new transaction detected
			log.Printf("🚨 ALERT: %s has new tx %s\n", addr, txid)
			alerts = append(alerts, Alert{
				Address: addr,
				TxID:    txid,
				Time:    time.Now(),
			})
			watched[addr] = txid
		}
		mu.Unlock()
	}
}

// Background loop
func startPolling() {
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		for {
			<-ticker.C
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

// HTTP handlers
func handleWatch(w http.ResponseWriter, r *http.Request) {
	var req WatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Address == "" {
		http.Error(w, "address required", http.StatusBadRequest)
		return
	}

	mu.Lock()
	watched[req.Address] = ""
	mu.Unlock()

	log.Println("Now watching address:", req.Address)
	w.WriteHeader(http.StatusCreated)
}

func handleAlerts(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	json.NewEncoder(w).Encode(alerts)
}

func main() {
	startPolling()

	http.HandleFunc("/watch", handleWatch)
	http.HandleFunc("/alerts", handleAlerts)

	log.Println("Server running on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
