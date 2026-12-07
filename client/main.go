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
	flag.Parse()
	args := flag.Args()

	if len(args) < 2 {
		fmt.Println(usage)
		os.Exit(1)
	}

	command := args[0]
	key := args[1]
	value := ""
	if command == "set" {
		if len(args) < 3 {
			fmt.Println(usage)
			os.Exit(1)
		}
		value = args[2]
	}

	nodes := strings.Split(*nodesFlag, ",")
	leader := findLeader(nodes)
	if leader == "" {
		fmt.Println("could not find a leader")
		os.Exit(1)
	}
	fmt.Println("using leader:", leader)

	url := "http://" + leader + "/keys/" + key

	var req *http.Request
	var err error
	if command == "set" {
		var data []byte
		data, err = json.Marshal(ValueBody{Value: value})
		if err != nil {
			fmt.Println("could not make json:", err)
			os.Exit(1)
		}
		req, err = http.NewRequest("PUT", url, bytes.NewBuffer(data))
	} else if command == "get" {
		req, err = http.NewRequest("GET", url, nil)
	} else if command == "delete" {
		req, err = http.NewRequest("DELETE", url, nil)
	} else {
		fmt.Println("unknown command:", command)
		fmt.Println(usage)
		os.Exit(1)
	}
	if err != nil {
		fmt.Println("could not make request:", err)
		os.Exit(1)
	}

	httpClient := http.Client{Timeout: 5 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		fmt.Println("request failed:", err)
		os.Exit(1)
	}

	respBody, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		fmt.Println("could not read response:", err)
		os.Exit(1)
	}

	fmt.Println("status:", resp.StatusCode)
	fmt.Print(string(respBody))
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
