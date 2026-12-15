package main

import (
	"errors"
	"net"
	"testing"
	"time"
)

type deadlineRecorder struct {
	net.Conn
	deadline time.Time
	err      error
}

func (r *deadlineRecorder) SetReadDeadline(t time.Time) error {
	r.deadline = t
	return r.err
}

func TestSubscriptionDeadline(t *testing.T) {
	if pingEvery*2 >= subscriptionSilence {
		t.Fatal("allow enough time for missed ticks")
	}
	r := new(deadlineRecorder)
	c := subscriptionConn{r}
	for _, requested := range []time.Time{{}, time.Now().Add(time.Hour)} {
		earliest := time.Now().Add(subscriptionSilence)
		if err := c.SetReadDeadline(requested); err != nil {
			t.Fatal(err)
		}
		if r.deadline.Before(earliest) || r.deadline.After(time.Now().Add(subscriptionSilence)) {
			t.Fatalf("unbounded or early read deadline %v", r.deadline)
		}
	}
	short := time.Now().Add(time.Second)
	r.err = errors.New("closed")
	if err := c.SetReadDeadline(short); !errors.Is(err, r.err) || !r.deadline.Equal(short) {
		t.Fatalf("short deadline or error lost: %v %v", r.deadline, err)
	}
}
