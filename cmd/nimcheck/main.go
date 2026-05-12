package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	endpoint := flag.String("url", "http://localhost:8000/v1/chat/completions", "NIM endpoint")
	flag.Parse()

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodPost, *endpoint, nil)
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("DOWN:", err)
		os.Exit(2)
	}
	defer resp.Body.Close()
	fmt.Printf("UP: status=%d endpoint=%s\n", resp.StatusCode, *endpoint)
}
