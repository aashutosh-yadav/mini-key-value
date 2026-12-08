package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// The client is a separate program, so it has its own copy of these types.

type ValueBody struct {
	Value string `json:"value"`
}

type StatusBody struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Leader string `json:"leader"`
}

const usage = "usage: go run ./client -nodes host:port,host:port set <key> <value> | get <key> | delete <key>"

func main() {
	nodesFlag := flag.String("nodes", "localhost:8080", "node addresses, separated by commas")
	retries := flag.Int("retries", 10, "how many times to try before giving up")
	flag.Parse()
	args := flag.Args()

	if len(args) < 2 {
		fmt.Println(usage)
		os.Exit(1)
	}

	command := args[0]
	key := args[1]

	// Work out the HTTP method and body once, so we can send the same request again.
	method := ""
	var data []byte
	if command == "set" {
		if len(args) < 3 {
			fmt.Println(usage)
			os.Exit(1)
		}
		method = "PUT"
		var err error
		data, err = json.Marshal(ValueBody{Value: args[2]})
		if err != nil {
			fmt.Println("could not make json:", err)
			os.Exit(1)
		}
	} else if command == "get" {
		method = "GET"
	} else if command == "delete" {
		method = "DELETE"
	} else {
		fmt.Println("unknown command:", command)
		fmt.Println(usage)
		os.Exit(1)
	}

	nodes := strings.Split(*nodesFlag, ",")

	// The leader can change at any moment (for example if it crashes),
	// so we find the leader again on every attempt.
	// set and delete are safe to repeat, so retrying is fine.
	for attempt := 1; attempt <= *retries; attempt++ {
		leader := findLeader(nodes)
		if leader == "" {
			fmt.Println("attempt", attempt, ": no leader found yet, waiting...")
			time.Sleep(1 * time.Second)
			continue
		}

		status, body, err := sendRequest(method, "http://"+leader+"/keys/"+key, data)
		if err != nil {
			fmt.Println("attempt", attempt, ": request to", leader, "failed:", err)
			time.Sleep(1 * time.Second)
			continue
		}
		if status == 503 {
			fmt.Println("attempt", attempt, ":", leader, "is not the leader any more, trying again...")
			time.Sleep(1 * time.Second)
			continue
		}

		fmt.Println("using leader:", leader)
		fmt.Println("status:", status)
		fmt.Print(body)
		return
	}

	fmt.Println("giving up after", *retries, "attempts")
	os.Exit(1)
}

// sendRequest sends one HTTP request and returns the status code and body.
func sendRequest(method string, url string, data []byte) (int, string, error) {
	req, err := http.NewRequest(method, url, bytes.NewReader(data))
	if err != nil {
		return 0, "", err
	}

	httpClient := http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, "", err
	}

	respBody, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return 0, "", err
	}

	return resp.StatusCode, string(respBody), nil
}

// findLeader asks each node for its /status and returns
// the address of the first node that says it is the leader.
// It returns "" if none of them is.
func findLeader(nodes []string) string {
	httpClient := http.Client{Timeout: 2 * time.Second}

	for _, node := range nodes {
		resp, err := httpClient.Get("http://" + node + "/status")
		if err != nil {
			fmt.Println("cannot reach", node)
			continue
		}

		var status StatusBody
		err = json.NewDecoder(resp.Body).Decode(&status)
		resp.Body.Close()
		if err != nil {
			fmt.Println("bad status from", node)
			continue
		}

		if status.State == "leader" {
			return node
		}
	}

	return ""
}
