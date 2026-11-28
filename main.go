package main

import "fmt"

const version = "0.1.0-dev"

func applicationBanner() string {
	return fmt.Sprintf("DFIR-Timeline v%s", version)
}

func main() {
	fmt.Println(applicationBanner())
}
