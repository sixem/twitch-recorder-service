package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	store := NewUserStore("users.txt")
	state := NewStateManager()

	userTick := time.NewTicker(10 * time.Second)
	pollTick := time.NewTicker(60 * time.Second)
	defer userTick.Stop()
	defer pollTick.Stop()

	// Signal handling
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	log.Println("twitch-recorder started")

	for {
		select {
		case <-userTick.C:
			if err := store.LoadIfChanged(); err != nil {
				log.Printf("error loading users: %v", err)
			}

		case <-pollTick.C:
			users := store.Users()
			log.Printf("poll tick (%d users)", len(users))

			// TEMP: assume everyone is online
			for _, user := range users {
				state.EnsureRecording(user)
			}

		case sig := <-sigCh:
			log.Printf("received signal %s, shutting down", sig)
			state.StopAll()

			// give children a moment to exit cleanly
			time.Sleep(2 * time.Second)

			log.Println("shutdown complete")
			return
		}
	}
}
