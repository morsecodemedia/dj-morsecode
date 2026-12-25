package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

func runMediaURLReview(address, trustedOrigin string, out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	result, err := remote.ReviewMedia(ctx, address, trustedOrigin)
	if err != nil {
		return fmt.Errorf("media URL review failed: %s", safeDiagnostic(err.Error()))
	}
	fmt.Fprintf(out, "Verified HTTP destinations · %s · %d playlist references\n", result.Host, result.References)
	return nil
}
