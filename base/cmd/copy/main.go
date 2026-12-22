// Command copy writes the shared screens and the kit's design system into the app it is run in.
package main

import (
	"log"

	"github.com/llocal-app/crm/base/copies"
)

func main() {
	if err := copies.Write("."); err != nil {
		log.Fatal(err)
	}
}
