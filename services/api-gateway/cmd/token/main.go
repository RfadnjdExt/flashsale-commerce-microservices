// Command token mencetak JWT untuk development. Di produksi, token datang dari layanan identitas.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"flashsale/pkg/shared/config"
	"flashsale/services/api-gateway/internal/usecase"
)

func main() {
	sub := flag.String("sub", "", "ID user")
	ttl := flag.Duration("ttl", time.Hour, "masa berlaku")
	flag.Parse()
	if *sub == "" {
		fmt.Fprintln(os.Stderr, "pakai: token -sub <user>")
		os.Exit(2)
	}
	secret := config.Get("JWT_SECRET", "dev-only-jwt-secret-jangan-dipakai-produksi")
	fmt.Println(usecase.Sign([]byte(secret), *sub, time.Now().Add(*ttl)))
}
