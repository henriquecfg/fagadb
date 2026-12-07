package main

import (
	"flag"
	"fmt"

	"fagadb/internal/server"
)

func main() {
	addr := flag.String("addr", server.DefaultAddr, "FagaDB server TCP address")
	flag.Parse()

	fmt.Printf("faga-cli (phase 0 scaffold) target server: %s\n", *addr)
	fmt.Println("Interactive RESP REPL will be implemented in Phase 6.")
}
