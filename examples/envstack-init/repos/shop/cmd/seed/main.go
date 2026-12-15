// Command seed loads demo orders once and exits.
package main

import "os"

func main() { _ = os.Getenv("DATABASE_URL") }
