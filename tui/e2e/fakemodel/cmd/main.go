// The fake model as a program, for trying the screen by hand: go run ./e2e/fakemodel/cmd [good|slow|hold|loop|fail|drop|talk]
package main

import (
	"fmt"
	"os"

	"github.com/KakkoiDev/untildone/tui/e2e/fakemodel"
)

func main() {
	m := fakemodel.New()
	if len(os.Args) > 1 {
		m.Set(fakemodel.Mode(os.Args[1]))
	}
	if err := m.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(m.URL())
	select {}
}
