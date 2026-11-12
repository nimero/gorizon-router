package livetail_test

import (
	"testing"
	"time"

	"gorizon-router/internal/livetail"
	"gorizon-router/internal/requestlog"
)

func TestPublishReachesEverySubscriber(t *testing.T) {
	hub := livetail.NewHub()
	first, stopFirst := hub.Subscribe()
	defer stopFirst()
	second, stopSecond := hub.Subscribe()
	defer stopSecond()

	hub.Publish(requestlog.Event{ModelRequested: "m", StatusCode: 200})

	for name, ch := range map[string]<-chan requestlog.Event{"first": first, "second": second} {
		select {
		case event := <-ch:
			if event.ModelRequested != "m" {
				t.Errorf("%s got %+v", name, event)
			}
		case <-time.After(time.Second):
			t.Errorf("%s received nothing", name)
		}
	}
}

func TestSlowSubscriberDoesNotBlock(t *testing.T) {
	hub := livetail.NewHub()
	_, stop := hub.Subscribe()
	defer stop()

	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			hub.Publish(requestlog.Event{})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish blocked on a full subscriber")
	}
}

func TestUnsubscribeClosesTheChannel(t *testing.T) {
	hub := livetail.NewHub()
	ch, stop := hub.Subscribe()
	stop()

	if _, ok := <-ch; ok {
		t.Error("channel still open after unsubscribe")
	}
	hub.Publish(requestlog.Event{})
}
