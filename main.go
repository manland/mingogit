package main

import (
	"fmt"
	"log"
)

func main() {
	fmt.Println("started")
	if err := InitRepo(); err != nil {
		log.Fatal(err)
	}

	fmt.Println("repo initialized in /tmp/root")
	fmt.Println("server listen on ssh 127.0.0.1:4545")
	fmt.Println("clone with `git clone ssh://127.0.0.1:4545/root`")
	if err := NewServerSsh().ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
