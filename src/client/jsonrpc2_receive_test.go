package client

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/bbernhard/signal-cli-rest-api/utils"
)

// startFakeSignalCli accepts connections like the JSON-RPC socket of
// signal-cli and answers subscribeReceive with the given reply. If message is
// set, it is written in the same write right after the reply, like signal-cli
// does when messages are already waiting.
func startFakeSignalCli(t *testing.T, reply string, message string) string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveFakeSignalCli(conn, reply, message)
		}
	}()
	return listener.Addr().String()
}

func serveFakeSignalCli(conn net.Conn, reply string, message string) {
	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		var request struct {
			Method string `json:"method"`
			Id     string `json:"id"`
		}
		if json.Unmarshal([]byte(line), &request) != nil || request.Method != "subscribeReceive" {
			continue
		}
		out := fmt.Sprintf(reply, request.Id) + "\n"
		if message != "" {
			out += message + "\n"
		}
		conn.Write([]byte(out))
	}
}

func startManualClient(t *testing.T, address string, account string) *JsonRpc2Client {
	client := NewJsonRpc2Client(utils.NewSignalCliApiConfig(), account, Manual)
	if err := client.Dial(address, 1); err != nil {
		t.Fatal(err)
	}
	go client.ReceiveData(account, "")
	return client
}

func TestManualReceiveModeDeliversMessageSentRightAfterSubscribing(t *testing.T) {
	const account = "+4915112345678"
	message := `{"jsonrpc":"2.0","method":"receive","params":{"subscription":0,"result":{"envelope":{"source":"+4915187654321","timestamp":1}}}}`
	address := startFakeSignalCli(t, `{"jsonrpc":"2.0","id":"%s","result":0}`, message)
	client := startManualClient(t, address, account)

	c, _, err := client.GetReceiveChannel(account)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case msg := <-c:
		if msg.Method != "receive" {
			t.Fatalf("got method %q, expected receive", msg.Method)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the message sent right after the subscription was dropped")
	}
}

func TestManualReceiveModeRemovesChannelWhenSubscribingFails(t *testing.T) {
	const account = "+4915112345678"
	address := startFakeSignalCli(t, `{"jsonrpc":"2.0","id":"%s","error":{"code":-1,"message":"failed"}}`, "")
	client := startManualClient(t, address, account)

	if _, _, err := client.GetReceiveChannel(account); err == nil {
		t.Fatal("expected an error when subscribing fails")
	}

	client.receivedMessagesMutex.Lock()
	defer client.receivedMessagesMutex.Unlock()
	if len(client.receivedMessagesChannels) != 0 || len(client.accountsByChannelUuid) != 0 {
		t.Fatalf("channel still registered: %d channels, %d accounts", len(client.receivedMessagesChannels), len(client.accountsByChannelUuid))
	}
}
