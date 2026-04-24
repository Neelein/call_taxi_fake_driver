package main

import (
	"call_taxi_fakeDriver/server"
	"log"

	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load("dotenv.env")
	server := server.CreateServer()
	log.Fatal(server.Start())
}
