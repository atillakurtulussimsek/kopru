//go:build !darwin && !linux

package main

import "fmt"

func main() { fmt.Println("Bu istemci yalnızca macOS ve Linux içindir.") }
