// The previous tool wrote unencrypted seeds. All entry points now require
// the same offline safeguards, two backups and a recovery drill.
package main

import (
	"starafter/internal/keymanager"
	"starafter/internal/operator"
)

func main() { operator.Main(keymanager.App()) }
