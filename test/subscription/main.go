// Test-only SIP internal RPC probe. Run in an isolated namespace with a
// standalone LiveKit dev server and Redis on loopback.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/livekit/protocol/rpc"
	"github.com/livekit/psrpc"
	"github.com/redis/go-redis/v9"
)

func main() {
	rc := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16379"})
	defer rc.Close()
	client, err := rpc.NewSIPInternalClient(psrpc.NewRedisMessageBus(rc))
	if err != nil {
		panic(err)
	}
	defer client.Close()
	id := fmt.Sprintf("probe%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req := &rpc.InternalCreateSIPParticipantRequest{
		SipCallId: "SIP_" + id, Address: "127.0.0.1:15061", Number: "1000", CallTo: "1001",
		RoomName: id, ParticipantIdentity: id, WsUrl: "ws://127.0.0.1:17880",
	}
	resp, err := client.CreateSIPParticipant(ctx, "lab", req, psrpc.WithRequestTimeout(2500*time.Millisecond))
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if resp.SipCallId != req.SipCallId || resp.ParticipantId == "" || resp.ParticipantIdentity != id {
		panic("invalid participant response")
	}
	fmt.Println("CreateSIPParticipant OK", resp.ParticipantId)
}
