package main

import (
	"log"
	"time"
)

func main() {
	store := NewUserStore("users.txt")
	state := NewStateManager()

	userTick := time.NewTicker(10 * time.Second)
	pollTick := time.NewTicker(60 * time.Second)
    
	defer userTick.Stop()
	defer pollTick.Stop()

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
		}
	}
}
