//go:build !linux

package main

import "log"

func main(){log.Fatal("Shared CER supervisor requires Linux")}
